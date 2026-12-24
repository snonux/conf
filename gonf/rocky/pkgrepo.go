package rocky

import (
	"git.buetow.org/conf/gonf/paths"
	. "git.buetow.org/gonf/api"
)

// PkgRepo configures public trust for the signed in-house Rocky repository.
type PkgRepo struct{ RequiresRoot }

// Config installs the pinned public key and requires RPM and metadata signatures.
// Publish and verify the signed repository before deploying this task.
func (PkgRepo) Config() {
	EnsureDir("/etc/pki/rpm-gpg", RootOwned)
	key := InstallFile("/etc/pki/rpm-gpg/RPM-GPG-KEY-f3s-rocky",
		paths.PackageKey("rocky-rpm.pub"), RootOwned)
	// DNF also maintains a separate per-repository keyring for metadata.
	// Its gpgkey points only to this controller-provisioned public file.
	trusted := Sh("rpmkeys --import /etc/pki/rpm-gpg/RPM-GPG-KEY-f3s-rocky",
		DependsOn(key), WithName("trust-f3s-rocky-rpm-key"))
	EnsureDir("/etc/yum.repos.d", RootOwned)
	InstallFile("/etc/yum.repos.d/f3s-dtail.repo",
		paths.GonfAsset("rocky", "f3s-dtail.repo"), RootOwned,
		DependsOn(trusted))
}
