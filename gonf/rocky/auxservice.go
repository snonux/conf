package rocky

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	. "git.buetow.org/gonf/api"
)

// The aux service of a host marked StatusHost.Aux (task ts4): a container
// built on the host itself, a local receiver for its events (an httpd with
// one CGI program that writes a spool), an hourly self-test, the host-local
// checks the status writer reads and the firewalld rules for its ports. All
// of it used to be installed by hand. Every file content comes from the
// host's gonf secrets (pis/<host>/aux/...), so this public recipe names only
// neutral paths and no address, port or program.
//
// These tasks are routine, not Operational: they join the rocky aggregate. A
// push that changes nothing restarts nothing: aux.service restarts only when
// its unit, image tag, config or token changed or the image was rebuilt. The
// image is rebuilt when the tagged image is missing or was built from another
// build context (its label, see auxImage). They need the extra address and the
// guard of Listen and Address in place first; those stay Operational, so no
// task here Needs them.
//
// What stays on the host and is never written by gonf: the image (built
// there, never pushed to or pulled from a registry), the service's state files in
// /var/lib/aux (created on its first start; they must survive, so gonf only
// asserts the directory), the file log in /var/log/aux and the events in the
// spool.

const (
	auxBuildDir    = "/opt/aux/build"
	auxEtc         = "/etc/aux"
	auxLogDir      = "/var/log/aux"
	auxStateDir    = "/var/lib/aux"
	auxReaderEtc   = "/etc/aux-reader"
	auxReaderLib   = "/var/lib/aux-reader"
	auxSpool       = auxReaderLib + "/spool"
	auxSpoolLabels = auxSpool + "(/.*)?"
	auxCGI         = "/var/www/cgi-bin/aux-reader.cgi"
	auxReaderConf  = "/etc/httpd/conf/aux-reader.conf"
	auxSelftest    = "/usr/local/sbin/aux-selftest"
	auxLocalChecks = "/etc/pi-status/local.json"
	auxOwner       = "aux:aux"
)

// auxContextLabel is the image label holding the hash of the build context
// the image was built from (auxContextHash).
const auxContextLabel = "aux.context"

// auxBuild builds the image ($1 is its tag, $2 the context hash it is
// labelled with) from the build context with the host's aux uid and gid,
// which the image's own aux user must share. The tag is a build argument
// too (AUX_TAG, ns4): the Dockerfile declares it before its package-upgrade
// layer, and a build argument's value is part of the cache key of every
// later RUN. So a build under a new tag (the monthly rebuild) misses the
// build cache from that layer on and fetches current packages, even when
// the base image and the context are unchanged; a rebuild under the same
// tag (a failed or unlabelled build) may still reuse the cache.
const auxBuild = `docker build --build-arg AUX_UID="$(id -u aux)" --build-arg AUX_GID="$(id -g aux)" ` +
	`--build-arg AUX_TAG="$1" --label "` + auxContextLabel + `=$2" -t "$1" ` + auxBuildDir

// auxImageCurrent succeeds when the image tagged $1 exists and carries the
// context hash $2. A missing image or one without the label (built by hand
// or before vs4) fails it, so the build runs.
const auxImageCurrent = `[ "$(docker image inspect --format '{{index .Config.Labels "` + auxContextLabel +
	`"}}' "$1" 2>/dev/null)" = "$2" ]`

// auxForeignFiles returns the find arguments that list the files in the
// service's directories that are not aux:aux 0640 or stricter, followed by
// action. The service opens its file log and its state files as root, before it
// drops to aux, so on a fresh host it creates them root-owned; the command
// aux-own-files of Service hands them over.
func auxForeignFiles(action ...string) []string {
	return append(List(auxLogDir, auxStateDir, "-type", "f",
		"(", "!", "-user", "aux", "-o", "!", "-group", "aux", "-o", "-perm", "/0137", ")"), action...)
}

// auxSpoolRule succeeds when the local SELinux file-context rule gives the
// spool the type httpd may write.
const auxSpoolRule = `semanage fcontext -l -C | awk -v p="$1" '$1 == p && $NF ~ /:httpd_sys_rw_content_t:/ {found = 1} END {exit !found}'`

// auxJSON validates a JSON file before it is installed.
func auxJSON() FileOption {
	return WithValidation("/usr/bin/python3", List("-c", "import json, sys; json.load(open(sys.argv[1]))", CandidatePath))
}

// eachAuxHost runs fn for every host marked Aux, with a reader of that
// host's secrets. The reader fails the record on a missing secret (see
// AuxSecret); other hosts get nothing.
func eachAuxHost(fn func(secret func(name string) string)) {
	EachHostNamed(func(host string, h StatusHost) {
		if !h.Aux {
			return
		}
		fn(func(name string) string {
			value, _ := AuxSecret(host, h, name)
			return value
		})
	})
}

// Account creates the aux system user and the directories its service writes.
//
// Account creates the user and group aux (a system account without a home or
// login shell; an existing one is left as it is) and asserts /var/log/aux
// (0750) and /var/lib/aux (0700, the service's state), both aux:aux. Their
// contents are never touched.
func (Aux) Account() {
	eachAuxHost(func(func(string) string) {
		user := User("aux", WithPrimaryGroup("aux"), WithSystem, WithHome("/nonexistent"), WithShell("/sbin/nologin"))
		Dir(auxLogDir, Perm(0o750, auxOwner), DependsOn(user))
		Dir(auxStateDir, Perm(0o700, auxOwner), DependsOn(user))
	})
}

// Receiver runs the local receiver that spools the service's events for the status writer.
//
// Receiver installs aux-reader-httpd, an httpd instance on 127.0.0.1 with one
// CGI program, its configuration in /etc/aux-reader (config.json root:apache
// 0640, the self-test's marker root 0600, the extra address) and the spool
// (apache 0750, with a local SELinux file-context rule so httpd may write
// it). The httpd configuration is checked with "httpd -t" before it is
// installed; a changed configuration or unit restarts the instance. The CGI
// program and config.json are read per request and restart nothing.
func (Aux) Receiver() {
	eachAuxHost(func(secret func(string) string) {
		pkgs := Packages("httpd-core", "python3", "policycoreutils-python-utils")
		Dir(auxReaderEtc, Perm(0o750, "root:apache"), DependsOn(pkgs))
		File(auxReaderEtc+"/config.json", WithContent(secret("reader/config.json")), Perm(0o640, "root:apache"), auxJSON())
		File(auxReaderEtc+"/marker", WithContent(secret("reader/marker")), RootPrivate)
		File(auxReaderEtc+"/address", WithContent(secret("address")), RootOwned)
		cgi := File(auxCGI, WithContent(secret("reader/aux-reader.cgi")), RootExec, DependsOn(pkgs))
		spool := auxReaderSpool(pkgs)
		conf := File(auxReaderConf, WithContent(secret("reader/httpd.conf")), RootOwned, DependsOn(cgi, spool),
			WithValidation("/usr/sbin/httpd", List("-t", "-f", CandidatePath)))
		SystemdUnits(FanIn(conf), UnitContent("aux-reader-httpd.service", secret("reader/aux-reader-httpd.service")),
			ActivateService("aux-reader-httpd", WithRestart))
	})
}

// auxReaderSpool declares the spool directory with a local SELinux file-context
// rule. gonf labels the directory when it creates it; a spool that is older than
// the rule needs the relabel.
func auxReaderSpool(pkgs Resource) Resource {
	Dir(auxReaderLib, RootOwned)
	rule := Command("semanage", List("fcontext", "-a", "-t", "httpd_sys_rw_content_t", auxSpoolLabels),
		Unless("sh", List("-c", auxSpoolRule, "aux-spool-rule", auxSpoolLabels)),
		WithName("aux-spool-fcontext"), DependsOn(pkgs))
	spool := Dir(auxSpool, Perm(0o750, "apache:apache"), DependsOn(rule))
	return Sh("restorecon -R "+auxSpool, OnChange(rule), DependsOn(spool))
}

// OptsService needs the account and the receiver, which the service posts its events to.
func (Aux) OptsService() TaskOptions {
	return TaskOptions{Needs(Aux.Account, Aux.Receiver)}
}

// Service runs the aux container, built on the host, with its config, log rotation and firewalld rules.
//
// Service installs the build context in /opt/aux/build and builds the image
// tagged in image.env (see auxImage), then installs image.env, the config
// /etc/aux/aux.conf (root:aux 0640, checked as JSON), the token file the
// container reads (/etc/aux-reader/token.env, root 0600), the unit and the
// logrotate file, and starts aux.service. A change of the unit, image.env,
// the config, the token or the image restarts it. Files the service created as
// root on its first start are then handed to aux (auxForeignFiles).
func (Aux) Service() {
	eachAuxHost(func(secret func(string) string) {
		build := auxImage(secret)
		Dir(auxEtc, RootOwned)
		env := File(auxEtc+"/image.env", WithContent(secret("image.env")), RootOwned, DependsOn(build))
		conf := File(auxEtc+"/aux.conf", WithContent(secret("aux.conf")), Perm(0o640, "root:aux"), auxJSON())
		token := File(auxReaderEtc+"/token.env", WithContent(secret("reader/token.env")), RootPrivate)
		File("/etc/logrotate.d/aux", WithContent(secret("aux.logrotate")), RootOwned)
		auxFirewall(secret("firewalld.rules"))
		running := SystemdUnits(UnitContent("aux.service", secret("aux.service")),
			FanIn(env, conf, token, build), ActivateService("aux", WithRestart))
		Command("find", auxForeignFiles("-exec", "chown", auxOwner, "{}", "+", "-exec", "chmod", "0640", "{}", "+"),
			Unless("find", auxForeignFiles(), ExpectNoStdout()),
			WithName("aux-own-files"), DependsOn(running))
	})
}

// auxBuildContext lists the files of the build context, below build/ in the
// host's aux secrets and in /opt/aux/build on the host.
var auxBuildContext = List("Dockerfile", "requirements.txt", "aux_webhook.py")

// auxImage installs the build context and returns the build step. The build
// runs when the tagged image is missing (a new tag, a fresh host) or its label
// differs from the hash of the context
// (auxContextHash): the context changed, or the last build failed and left
// the image of an older context or none. A push after a successful build
// skips it. The hash leaves the tag out on purpose: a new tag already
// builds (the tagged image is missing), and auxBuild passes the tag as a
// build argument so that build does not reuse an older cached layer. The
// image is local only: aux.service runs it with --pull never.
// A build can take longer than gonf's default -cmd-timeout of 5m; pass a
// longer one when the context or the tag changes.
func auxImage(secret func(string) string) (build Resource) {
	EnsureDir("/opt/aux", RootOwned)
	Dir(auxBuildDir, RootOwned)
	var context []Dependency
	contents := make([]string, 0, len(auxBuildContext))
	for _, name := range auxBuildContext {
		content := secret("build/" + name)
		contents = append(contents, content)
		context = append(context, File(auxBuildDir+"/"+name, WithContent(content), RootOwned))
	}
	tag, hash := auxImageTag(secret("image.env")), auxContextHash(contents)
	return Command("sh", List("-ec", auxBuild, "aux-build", tag, hash),
		Unless("sh", List("-c", auxImageCurrent, "aux-image-current", tag, hash)),
		WithName("aux-image-build"), DependsOn(context...))
}

// auxContextHash returns the SHA-256, in hex, of the build command and the
// build context's files (auxBuildContext order), each length-prefixed so no
// two contexts share a hash. A changed build command therefore rebuilds too.
// The host's aux uid and gid are build arguments but not hashed: they are
// read on the host at build time.
func auxContextHash(contents []string) string {
	sum := sha256.New()
	fmt.Fprintf(sum, "%d:%s", len(auxBuild), auxBuild)
	for i, content := range contents {
		fmt.Fprintf(sum, "%d:%s:%d:%s", len(auxBuildContext[i]), auxBuildContext[i], len(content), content)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// auxImageTag returns the tag of image.env, which must be one line
// AUX_IMAGE=<tag>. A tag naming a registry (with a "/") or holding
// whitespace or quotes is refused: the image must stay a local one.
func auxImageTag(env string) string {
	tag, ok := strings.CutPrefix(strings.TrimSpace(env), "AUX_IMAGE=")
	if !ok || tag == "" || strings.ContainsAny(tag, "/ \t\n'\"$") {
		Refuse("Command", "aux-image-build", errors.New("aux/image.env must be one AUX_IMAGE=<local tag> line"))
		return ""
	}
	return tag
}

// auxFirewall adds the permanent firewalld rich rules of the secret, one per
// line in the form "firewall-cmd --list-rich-rules" prints, to the public
// zone, and reloads firewalld once after a new one. It is additive: a rule
// removed from the secret stays on the host until it is removed by hand
// (--remove-rich-rule). The commands carry the rules, so they are sensitive.
func auxFirewall(rules string) {
	var added []Dependency
	for i, rule := range strings.Split(strings.TrimSpace(rules), "\n") {
		if rule = strings.TrimSpace(rule); rule == "" {
			continue
		}
		added = append(added, Command("firewall-cmd", List("--permanent", "--zone=public", "--add-rich-rule="+rule),
			Unless("firewall-cmd", List("--permanent", "--zone=public", "--query-rich-rule="+rule)),
			WithName(fmt.Sprintf("aux-firewall-rule-%d", i+1)), WithSensitive))
	}
	if len(added) > 0 {
		Command("sh", List("-ec", "firewall-cmd --check-config && firewall-cmd --reload"),
			OnChange(added...), WithName("aux-firewall-reload"))
	}
}

// OptsSelftest runs after the service, which the self-test contacts.
func (Aux) OptsSelftest() TaskOptions {
	return TaskOptions{Needs(Aux.Service)}
}

// Selftest installs the hourly self-test of the path from the service to the status file.
//
// Selftest installs /usr/local/sbin/aux-selftest with its oneshot service and
// hourly timer, and starts the timer. Each run contacts the service from
// the host with the marker of the receiver's configuration, which the
// receiver stores as a self-test; the status writer fails its check when the
// newest self-test is too old.
func (Aux) Selftest() {
	eachAuxHost(func(secret func(string) string) {
		script := File(auxSelftest, WithContent(secret("selftest/aux-selftest")), RootExec, WithParents, WithSyntaxCheck)
		SystemdUnits(
			FanIn(script),
			UnitContent("aux-selftest.service", secret("selftest/aux-selftest.service")),
			UnitContent("aux-selftest.timer", secret("selftest/aux-selftest.timer")),
			ActivateTimer("aux-selftest"))
	})
}

// OptsChecks installs the checks once the writer that reads them and everything they check are in place.
func (Aux) OptsChecks() TaskOptions {
	return TaskOptions{Needs(Status.Writer, Aux.Service, Aux.Selftest)}
}

// Checks adds the service's checks and its events as alerts to the status file.
//
// Checks installs /etc/pi-status/local.json, the host-local checks of
// pi-status (see Status.Writer): the unit, its sockets, the receiver and the
// age of the newest self-test as health items, and every other event in the
// spool as an alert. The writer reads it on its next run; nothing restarts.
func (Aux) Checks() {
	eachAuxHost(func(secret func(string) string) {
		EnsureDir("/etc/pi-status", RootOwned)
		File(auxLocalChecks, WithContent(secret("local.json")), RootOwned, auxJSON())
	})
}
