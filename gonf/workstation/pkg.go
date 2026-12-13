package workstation

import (
	"git.buetow.org/conf/gonf/paths"
	. "git.buetow.org/gonf/api"
)

// Pkg contains tasks that mutate the system package database.
type Pkg struct {
	RequiresRoot
}

// Opendoas installs opendoas and a passwordless wheel doas.conf (Fedora).
//
// Opendoas is a small, always-safe package task separate from the full
// workstation set in Fedora: every Fedora host should have doas even when
// pkg_fedora is not applied. Kept out of Fedora()'s Packages list so both
// tasks can run in one plan without a duplicate Package[opendoas].
// /etc/doas.conf is converged to permit nopass :wheel (Fedora's stock
// comment line kept).
func (Pkg) Opendoas() {
	pkg := Package("opendoas")
	InstallFile("/etc/doas.conf", paths.GonfAsset("workstation", "doas.conf"), RootOwned, DependsOn(pkg))
}

// FishTools installs fzf and zoxide (Fedora).
//
// FishTools keeps the interactive fish toolchain present on every Fedora
// host even when the full pkg_fedora workstation set is not applied. fzf is
// kept out of Fedora()'s Packages list so both tasks can share one plan.
func (Pkg) FishTools() {
	Packages("fzf", "zoxide")
}

// Taskwarrior installs Taskwarrior 3.x (Fedora package "task").
//
// Taskwarrior is separate from the full pkg_fedora workstation set so every
// Fedora host gets the CLI even when that set is not applied. The package
// name is "task" (3.x); Fedora's "task2" is the retired 2.x line. Kept out
// of Fedora()'s Packages list so both tasks can share one plan.
func (Pkg) Taskwarrior() {
	Package("task")
}

// Helix installs the helix editor (Fedora).
//
// Helix is separate from the full pkg_fedora workstation set so every Fedora
// host gets hx even when that set is not applied. home_helix only syncs
// ~/.config/helix. harper-ls is not a Fedora package; dotfiles home_harper
// installs that binary for the prose checks languages.toml already enables.
func (Pkg) Helix() {
	Package("helix")
}

// Lazygit installs the lazygit git TUI (Fedora).
//
// Lazygit is separate from the full pkg_fedora workstation set so every
// Fedora host gets lazygit even when that set is not applied. home_lazygit
// only syncs ~/.config/lazygit.
func (Pkg) Lazygit() {
	Package("lazygit")
}

// ghosttyCoprRepo is the repo file "dnf copr enable scottames/ghostty"
// writes. Ghostty is in neither Fedora nor Flathub; the COPR builds for
// every current Fedora release, so $releasever keeps it valid across
// upgrades. gpgcheck stays on with the COPR project's own key.
const ghosttyCoprRepo = `[copr:copr.fedorainfracloud.org:scottames:ghostty]
name=Copr repo for ghostty owned by scottames
baseurl=https://download.copr.fedorainfracloud.org/results/scottames/ghostty/fedora-$releasever-$basearch/
type=rpm-md
skip_if_unavailable=True
gpgcheck=1
gpgkey=https://download.copr.fedorainfracloud.org/results/scottames/ghostty/pubkey.gpg
repo_gpgcheck=0
enabled=1
enabled_metadata=1
`

// Ghostty installs the Ghostty terminal from the scottames/ghostty COPR (Fedora).
//
// The repo file is managed directly (same content and name dnf copr enable
// uses) instead of shelling out to dnf copr. The package conflicts with
// nothing installed: its fish completion lives in vendor_completions.d, and
// its xterm-ghostty terminfo differs from ncurses-term's g/ghostty entry.
func (Pkg) Ghostty() {
	repo := File("/etc/yum.repos.d/_copr:copr.fedorainfracloud.org:scottames:ghostty.repo",
		WithContent(ghosttyCoprRepo), RootOwned)
	Package("ghostty", DependsOn(repo))
}

func (Pkg) OptsFirefox() TaskOptions { return TaskOptions{WhenHostnameContains("earth")} }

// Firefox installs Firefox (Fedora).
//
// Firefox is earth's default browser; zen keeps qutebrowser, so it stays
// out of Fedora()'s shared Packages list and the task is guarded to earth.
func (Pkg) Firefox() {
	Package("firefox")
}

// Fedora installs Fedora packages.
//
// Fedora installs the workstation package set. It also uninstalls the Rex
// deployment tool: every Rexfile it used to run (this repo's and conf's) has
// been ported to gonf and retired, so an explicit absent resource converges
// hosts that still carry it instead of merely no longer installing it.
// aerc is part of the set, converging home_aerc's /usr/bin/aerc prerequisite
// with the workstation packages instead of leaving it to a manual install.
// gron is gone: Fedora retired its package, so the entry would fail every
// dnf apply; reinstall with "go install github.com/tomnomnom/gron@latest"
// if it is ever needed again.
// opendoas lives in Opendoas; fzf and zoxide in FishTools; task in Taskwarrior;
// helix in Helix; lazygit in Lazygit; firefox in Firefox (earth only, zen keeps
// qutebrowser); syncthing in System.Syncthing, next to its service.
func (Pkg) Fedora() {
	NoPackage("Rex")
	Packages(
		"qutebrowser",
		"fd-find",
		"nodejs-bash-language-server",
		"fortune-mod",
		"ncdu",
		"ack",
		"aerc",
		"bat",
		"ctags",
		"golang",
		"gopls",
		"gpaste",
		"htop",
		"java-latest-openjdk-devel",
		"lynx",
		"make",
		"nodejs22",
		"perl-File-Slurp",
		"ripgrep",
		"ruby",
		"sqlite",
		"strace",
		"tig",
		"tmux",
		"sway-config-fedora",
		"sway",
		"waybar",
		"zathura",
		"flameshot",
	)
}

// Term installs the terminal toolchain, user paul, and passwordless sudo (Fedora).
//
// Term is not in the workstation aggregate, so workstation on earth or zen
// does not run it. It installs fish, golang, git, openssh-clients, curl,
// helix, lazygit, task, fzf, zoxide, sudo, and the TUI subset of Fedora
// (ncdu, aerc, htop, lynx, tig, tmux). It does not install zsh, sway,
// waybar, qutebrowser, or the other pkg_fedora packages. Overlap with
// pkg_helix and the other pkg_* tasks is fine: they are not planned together.
//
// paul can sudo with no password. The drop-in is mode 0440 root:root and
// visudo -cf must accept it. No password is set or stored. The pod that
// runs this image stays unprivileged; sudo works because the binary is
// setuid, so that pod must not set allowPrivilegeEscalation to false.
//
// paul is created with home /home/paul and login shell /usr/bin/fish.
// WithShell and WithCreateHome apply only when the account is missing.
// WithManageHome does not create a directory (it only rewrites an existing
// account's passwd home field), so the home directory is requested with
// WithCreateHome. This task does not call system_fish_shell: that uses
// WithManageShell and would rewrite paul's shell on earth, zen, and rocky.
//
// ttyd is not installed here. The term image is built on the public
// webterm base (github.com/snonux/webterm), which installs the pinned,
// sha256-checked ttyd and already creates paul and the same sudoers line;
// this task converges those values again and adds the homelab toolchain.
func (Pkg) Term() {
	pkgs := Packages(
		"fish",
		"golang",
		"git",
		"openssh-clients",
		"curl",
		"helix",
		"lazygit",
		"task",
		"fzf",
		"zoxide",
		"ncdu",
		"aerc",
		"htop",
		"lynx",
		"tig",
		"tmux",
		"sudo",
	)
	User("paul",
		WithHome("/home/paul"),
		WithShell("/usr/bin/fish"),
		WithCreateHome,
		DependsOn(pkgs))
	// 0440 root:root. sudo ignores a drop-in that is group- or world-writable.
	sudoers := File("/etc/sudoers.d/paul",
		WithContent("paul ALL=(ALL) NOPASSWD: ALL\n"),
		Perm(0o440, Root),
		DependsOn(pkgs))
	Sh("visudo -cf /etc/sudoers.d/paul", DependsOn(sudoers))
}
