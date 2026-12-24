package netbsd

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// PkgRepo configures pi0/pi1 to trust our own signed packages.
type PkgRepo struct{ RequiresRoot }

// Config installs the certificate and pkg_install.conf for signed fleet packages.
//
// The file is not /etc/pkg_install.conf: that would demand a signature from
// the official pkgsrc packages too, which have none. The unattended script and
// manual installs name it with "pkg_add -C".
func (PkgRepo) Config() {
	EnsureDir("/etc/f3s-pkgrepo", RootOwned)
	InstallFile("/etc/f3s-pkgrepo/netbsd-pkg.pem",
		paths.PackageKey("netbsd-pkg.pem"), RootOwned)
	InstallFile("/etc/f3s-pkgrepo/pkg_install.conf",
		paths.GonfAsset("netbsd", "f3s-pkg_install.conf"), RootOwned)
}
