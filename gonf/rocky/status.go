package rocky

import (
	. "github.com/snonux/gonf/api"

	"github.com/snonux/conf/gonf/paths"
)

// Status publishes a small JSON status file on pi2/pi3 that the frontends'
// Gogios reads over wg0 (tasks tr4, pr4). Writer creates the file every
// minute; Server serves it on wg0, port 8008, to the frontends only (Mesh.Zone
// opens the port for their wg0 addresses).
//
// Register with OnCluster(cluster.NameRockyPis); every member needs StatusHost.
type Status struct {
	RequiresRoot
}

// StatusHost is a Rocky Pi's addresses for the status file (host data).
type StatusHost struct {
	LAN string // address Pi-hole answers DNS on, checked by the writer
	WG4 string // wg0 IPv4 address the server listens on
	WG6 string // wg0 IPv6 address the server listens on
	// Aux marks a host with host-local settings in gonf secrets
	// (pis/<host>/aux/...). They are then required: a controller without
	// them must fail, not silently apply the defaults (see AuxSecret).
	Aux bool
}

const (
	statusWriter = "/usr/local/sbin/pi-status"
	statusClear  = "/usr/local/sbin/pi-status-clear"
	// statusClearLink makes "sudo pi-status-clear" work: sudo's secure_path
	// on the Rocky Pis (/sbin:/bin:/usr/sbin:/usr/bin) lacks /usr/local/sbin.
	statusClearLink = "/usr/sbin/pi-status-clear"
	statusDir       = "/var/www/status"
	statusUnits     = "/etc/systemd/system/"
	statusConf      = "/etc/httpd/conf/pi-status.conf"
)

// statusTemplate is the data of the per-host templates.
type statusTemplate struct {
	Host string
	StatusHost
}

// Writer writes the status file every minute through a systemd timer.
//
// Writer installs pi-status and its timer. The script refuses to write
// before the clock is synchronised, which it asks chronyd over its command
// port rather than with chronyc: the unit's NoNewPrivileges=yes denies the
// SELinux transition to chronyc_t (8t4). A run that fails leaves the old file,
// which the reader then reports as too old. pi-status-clear archives the
// alerts a status file has shown; it only matters on a host with
// host-local checks (an optional /etc/pi-status/local.json, see pi-status).
// It stays in /usr/local/sbin with the writer, and a symlink in /usr/sbin
// lets "sudo pi-status-clear" find it through sudo's secure_path (vs4).
//
// httpd may only read httpd_sys_content_t. A new directory gets the label of
// its parent, not the one the policy names: on pi2 /var/www/status was
// created before httpd-filesystem labelled /var/www, became var_t, and httpd
// answered 403. So restorecon runs whenever a label below statusDir differs
// from the policy; the file the writer then creates inherits the right one.
func (Status) Writer() {
	pkgs := Packages("python3", "bind-utils")
	EnsureDir("/usr/local/sbin", RootOwned)
	script := InstallFile(statusWriter, paths.GonfAsset("rocky", "pi-status"), RootExec, DependsOn(pkgs))
	clearScript := InstallFile(statusClear, paths.GonfAsset("rocky", "pi-status-clear"), RootExec, DependsOn(pkgs))
	Symlink(statusClearLink, statusClear, DependsOn(clearScript))
	EnsureDir("/var/www", RootOwned)
	dir := EnsureDir(statusDir, RootOwned)
	Command("restorecon", List("-R", statusDir),
		Unless("sh", List("-c", `[ -z "$(restorecon -Rn -v `+statusDir+`)" ]`)),
		WithName("status-relabel"), DependsOn(dir))
	EachHostNamed(func(host string, h StatusHost) {
		data := statusTemplate{Host: host, StatusHost: h}
		service := InstallFile(statusUnits+"pi-status.service", paths.GonfAsset("rocky", "pi-status.service.tmpl"),
			WithTemplateData(data), RootOwned)
		timer := InstallFile(statusUnits+"pi-status.timer", paths.GonfAsset("rocky", "pi-status.timer"), RootOwned)
		SystemdUnits(FanIn(script, dir, service, timer), ActivateTimer("pi-status"))
	})
}

// OptsServer opens the port and installs the writer first. Mesh.Service
// brings up the tunnel with its firewall gate (Mesh.Bind) before the server,
// whose unit would otherwise start the tunnel itself.
func (Status) OptsServer() TaskOptions {
	return TaskOptions{Needs(Status.Writer, Mesh.Zone, Mesh.Service)}
}

// Server serves the status file on wg0, port 8008, with its own httpd.
//
// Server installs httpd-core and runs it as pi-status-httpd with its own
// configuration, validated with "httpd -t" before it is installed. The unit
// is tied to wg-quick@wg0, whose addresses it listens on, so starting it
// starts the tunnel too. It is therefore only declared once the generator has
// installed wg0.conf, like Mesh.Service; until then the task does nothing.
// A changed configuration or unit restarts it.
func (Status) Server() {
	pkg := Package("httpd-core")
	WhenPathExists(meshConf, func() {
		EachHostNamed(func(host string, h StatusHost) {
			data := statusTemplate{Host: host, StatusHost: h}
			conf := InstallFile(statusConf, paths.GonfAsset("rocky", "pi-status-httpd.conf.tmpl"),
				WithTemplateData(data), RootOwned, DependsOn(pkg),
				WithValidation("/usr/sbin/httpd", List("-t", "-f", CandidatePath)))
			unit := InstallFile(statusUnits+"pi-status-httpd.service", paths.GonfAsset("rocky", "pi-status-httpd.service"), RootOwned)
			SystemdUnits(FanIn(conf, unit), ActivateService("pi-status-httpd", WithRestart))
		})
	})
}
