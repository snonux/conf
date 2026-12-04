package frontends

import (
	. "github.com/snonux/gonf/api"
)

// goVanityHost serves forge-neutral project URLs: Go import paths
// git.buetow.org/<name>, and browser and git clone links that redirect to the
// forge with their sub-path kept, so neither module paths nor blog links name
// the forge that happens to host a repository.
const goVanityHost = "git.buetow.org"

// goVanityCGI answers every git.buetow.org/<name>[/...] request (see the
// script's header): the go-import page for ?go-get=1, else a 302 to
// github.com/snonux/<name>[/<rest>][?<query>]. It is dynamic on purpose, so a new project needs
// no change here. A plain httpd redirect cannot do the go-get half: the go
// command needs a 200 page whose go-import prefix matches the requested
// path, and httpd can neither branch on the query string nor template a body.
const goVanityCGI = "/var/www/cgi-bin/govanity"

// goVanityShell is the chroot copy of the static /bin/sh the CGI runs under
// (slowcgi chroots to /var/www, which has no shell of its own).
const goVanityShell = "/var/www/bin/sh"

// goVanityLegacyRoot held the static per-module pages this CGI replaced.
const goVanityLegacyRoot = "/var/www/htdocs/" + goVanityHost

// goVanity installs the CGI, its shell and slowcgi (stock flags: chroot
// /var/www, user www, socket /var/www/run/slowcgi.sock), and removes the
// former static pages. It returns the slowcgi service for httpd to wait on.
func goVanity() Resource {
	EnsureDir("/var/www/bin", Perm(0o755, "root:bin"))
	EnsureDir("/var/www/cgi-bin", Perm(0o755, "root:bin"))
	shell := Command("install", List("-o", "root", "-g", "bin", "-m", "0555", "/bin/sh", goVanityShell),
		WithName("govanity-chroot-sh"),
		Unless("cmp", List("-s", "/bin/sh", goVanityShell)))
	script := InstallFile(goVanityCGI, frontendAsset("govanity.cgi"), Perm(0o555, "root:bin"))
	NoDir(goVanityLegacyRoot, WithPrune)
	return Service("slowcgi", WithFlags(""), DependsOn(shell, script))
}
