package netbsd

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/openpaper"
	"git.buetow.org/conf/gonf/paths"
)

// OpenPaper installs the image CGI on pi0/pi1. The picture tree is not
// part of this recipe: sync_openpaper.sh copies it and chowns it
// root:wheel, and a Dir on that path would fight the sync.
//
// Adding the CGI does not restart bozohttpd. The daemon already runs with
// -c, and this recipe does not adopt /etc/rc.d/bozohttpd.
type OpenPaper struct{ RequiresRoot }

const (
	openPaperRoot  = "/var/openpaper"
	openPaperLog   = "/var/openpaper/log"
	openPaperTmp   = "/var/openpaper/tmp"
	openPaperCGI   = "/usr/local/libexec/cgi-bin/openpaper"
	openPaperAllow = "/var/openpaper/frames"
	// NetBSD newsyslog.conf: path, owner, mode, count, size, hours, flags.
	// Weekly or at 1024 KB, eight generations, gzip, no signal. The size
	// is kilobytes. A cap stays even though a 403 no longer logs headers:
	// the file is on /var, and weekly alone would let it grow until then.
	// Same columns as the daily.log line in periodic.go.
	openPaperNewsyslog = "/var/openpaper/log/access.log\t_httpd:_httpd\t640  8    1024 168  ZN"
)

// Dirs creates /var/openpaper, its log directory and the CGI's scratch one.
//
// The log directory is root's (0750 root:_httpd): newsyslog rotates there as
// root and follows symlinks when it chmods and chowns the old generations, so
// a directory the web user could write to would hand it any root file (task
// nf5). The CGI only appends to the existing log; its temp files go to
// /var/openpaper/tmp (0700 _httpd:_httpd), which no root job touches. Dir,
// not EnsureDir, so an existing directory converges to this owner.
// openpaper-l is left alone.
func (OpenPaper) Dirs() {
	Dir(openPaperRoot, RootOwned)
	Dir(openPaperLog, Perm(0o750, "root:_httpd"))
	Dir(openPaperTmp, Perm(0o700, "_httpd:_httpd"))
}

// OptsAllow records the directories before the allowlist file.
func (OpenPaper) OptsAllow() TaskOptions {
	return TaskOptions{Needs(OpenPaper.Dirs)}
}

// Allow writes /var/openpaper/frames from the same frame addresses the
// lab-final PF permit uses. _httpd can read it; it is not a secret.
func (OpenPaper) Allow() {
	File(openPaperAllow, WithContent(openpaper.AllowFile()), RootOwned)
}

// OptsCGI records the allowlist before the script that reads it.
func (OpenPaper) OptsCGI() TaskOptions {
	return TaskOptions{Needs(OpenPaper.Dirs, OpenPaper.Allow)}
}

// CGI installs /usr/local/libexec/cgi-bin/openpaper (0555 root:wheel).
// 0555, not 0755: the script is not rewritten in place. bozohttpd is not
// restarted; a new file in the existing CGI directory is enough.
func (OpenPaper) CGI() {
	InstallFile(openPaperCGI, paths.GonfAsset("netbsd", "openpaper.cgi"),
		Perm(0o555, "root:wheel"))
}

// OptsLog records the log directory before the file and its newsyslog line.
func (OpenPaper) OptsLog() TaskOptions {
	return TaskOptions{Needs(OpenPaper.Dirs)}
}

// Log creates /var/openpaper/log/access.log (0640 _httpd) and rotates it
// with newsyslog. The CGI appends; newsyslog runs as root and can rotate it.
func (OpenPaper) Log() {
	EnsureFile("/var/openpaper/log/access.log", Perm(0o640, "_httpd:_httpd"))
	// WithKeyedLine replaces the previous line for this path. WithLine
	// would append the new size and leave the uncapped line in place.
	File("/etc/newsyslog.conf",
		WithKeyedLine("/var/openpaper/log/access.log", openPaperNewsyslog),
		WithMode(0o644))
}
