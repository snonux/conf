// Package paths holds filesystem roots used by configuration tasks.
package paths

import (
	"path"
	"path/filepath"
)

// Repo roots used when declaring resources. Conf is this repository's
// checkout on the controller: ~/git/conf, or GONF_CONF_ROOT when set, which
// gonf.sh sets to the checkout it runs from so a second worktree records its
// own assets. Recipes do not join onto these roots themselves: they go
// through the *Asset helpers below, so each tree has one path-join
// implementation and a rename only needs an edit here.
var (
	Conf      = checkoutRoot("GONF_CONF_ROOT", "conf")
	Frontends = filepath.Join(Conf, "frontends")
	Garage    = filepath.Join(Conf, "f3s", "garage")
	FHosts    = filepath.Join(Conf, "f3s", "freebsd-hosts")
	Pihole    = filepath.Join(Conf, "f3s", "pihole", "docker-pi")
	RNodes    = filepath.Join(Conf, "f3s", "r-nodes")
)

// FrontendAsset returns the controller-local path of a source-controlled
// asset under the repository's top-level frontends/ tree, such as
// etc/pf.conf.tpl or scripts/unattended-upgrade.sh. It is the one
// implementation of that path-join: the frontends package reaches it through
// legacyFrontendAsset, and the rocky, openbsd, freebsd and netbsd packages
// call it directly for the scripts/ and systemd/ assets they share.
func FrontendAsset(relativePath string) string {
	return filepath.Join(Frontends, relativePath)
}

// GonfAsset returns the controller-local path of a source-controlled asset
// under a gonf/<pkg> package's own assets directory, such as
// gonf/openbsd/assets/unattended-upgrade-services. It is the one shared
// implementation of that path-join for every gonf/<pkg>/assets consumer
// (frontends, openbsd, freebsd, netbsd), so a rename of the per-package
// assets directory only needs to change here.
func GonfAsset(pkg, name string) string {
	return filepath.Join(Conf, "gonf", pkg, "assets", name)
}

// PackageAsset returns a package-maintained asset under packages/files.
func PackageAsset(relativePath string) string {
	return filepath.Join(Conf, "packages", "files", relativePath)
}

// PackageKey returns a source-controlled public package trust anchor.
func PackageKey(name string) string {
	return filepath.Join(Conf, "packages", "keys", name)
}

// GarageAsset returns the controller-local path of a source-controlled Garage
// asset such as etc/garage.toml.tmpl.
func GarageAsset(relativePath string) string {
	return filepath.Join(Garage, relativePath)
}

// FHostAsset returns the controller-local path of a source-controlled
// FreeBSD f-host asset such as carp/carp-auto-failback.sh.
func FHostAsset(relativePath string) string {
	return filepath.Join(FHosts, relativePath)
}

// PiholeAsset returns the controller-local path of a source-controlled
// Pi-hole (pi2/pi3 Docker) asset such as docker-compose.yml.
func PiholeAsset(relativePath string) string {
	return filepath.Join(Pihole, relativePath)
}

// ToolAsset returns the controller-local path of a file under the
// repository's tools/ tree, such as the controller-built
// check_syncthing/check_syncthing.openbsd-amd64.
func ToolAsset(relativePath string) string {
	return filepath.Join(Conf, "tools", relativePath)
}

// RNodeAsset returns the controller-local path of a source-controlled r-node
// asset such as nfs-mount-monitor/nfs-mount-monitor.service.
func RNodeAsset(relativePath string) string {
	return filepath.Join(RNodes, relativePath)
}

// FrontendSecret returns the logical path passed to api.MustSecret or
// api.OptionalSecret. Secret helpers resolve it beneath ./secrets, not beneath
// the source asset directory: FrontendSecret("etc/rsync/shuriken.password")
// resolves to ./secrets/frontends/etc/rsync/shuriken.password.
func FrontendSecret(relativePath string) string {
	return path.Join("frontends", relativePath)
}

// FHostSecret returns the logical path passed to api.MustSecret or
// api.OptionalSecret for FreeBSD f-host controller secrets, such as
// goprecords/f0.token (secrets/freebsd-hosts/goprecords/f0.token when it
// falls back to a file).
func FHostSecret(relativePath string) string {
	return path.Join("freebsd-hosts", relativePath)
}

// PiSecret returns the logical path passed to api.MustSecret or
// api.OptionalSecret for Raspberry Pi controller secrets, such as
// goprecords/pi0.token (secrets/pis/goprecords/pi0.token).
func PiSecret(relativePath string) string {
	return path.Join("pis", relativePath)
}

// PiAuxSecret returns the logical path of a host-local value of a Pi marked
// for extra settings (rocky.StatusHost.Aux, etchosts' aux rows), such as
// PiAuxSecret("pi3", "address") -> pis/pi3/aux/address. The values stay out
// of this public repository; rocky.AuxSecret and etchosts both read them
// through this one path-join.
func PiAuxSecret(host, name string) string {
	return PiSecret(path.Join(host, "aux", name))
}

// TriggerfishSecret returns the logical path of a router controller secret,
// such as TriggerfishSecret("aux/forward") -> triggerfish/aux/forward (the
// aux forward of the lab-final profile, triggerfish.AuxForward).
func TriggerfishSecret(relativePath string) string {
	return path.Join("triggerfish", relativePath)
}

// CameraSecret returns the logical path of an IP camera credential, such as
// CameraSecret("incam0/admin") -> cameras/incam0/admin (gonf camera).
func CameraSecret(relativePath string) string {
	return path.Join("cameras", relativePath)
}

// GarageSecret returns the logical path passed to api.MustSecret or
// api.OptionalSecret for Garage controller secrets.
func GarageSecret(relativePath string) string {
	return path.Join("garage", relativePath)
}
