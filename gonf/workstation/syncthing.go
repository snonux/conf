package workstation

import . "git.buetow.org/gonf/api"

// syncthingUnit is Fedora's templated system unit running Syncthing as paul.
// It starts at boot without a login session, unlike the user unit
// syncthing.service, which earth leaves disabled.
const syncthingUnit = "syncthing@paul"

func (System) OptsSyncthing() TaskOptions {
	return TaskOptions{WhenLinux(), WhenHostnameIn("earth", "zen")}
}

// Syncthing installs Syncthing and runs it as paul via syncthing@paul (earth, zen).
//
// Syncthing only installs the package and keeps the system unit enabled and
// running. It is the package's only declaration (pkg_fedora no longer lists
// it), so both tasks can share one plan. The daemon's own configuration
// (pairing with the f3s hub, the Notes and Documents folders, the ~/Notes
// and ~/Documents links) is per-user state, set up afterwards by the
// dotfiles task home_syncthing through "syncthing cli". No restart on
// package updates: Syncthing restarts itself after an upgrade.
func (System) Syncthing() {
	pkg := Package("syncthing")
	Service(syncthingUnit, DependsOn(pkg))
}
