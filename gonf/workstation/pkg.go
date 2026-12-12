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

// ttydRelease is the pinned upstream stable release (tag 1.7.7). The
// x86_64 asset is the raw binary ttyd.x86_64, not a tarball:
// https://github.com/tsl0922/ttyd/releases/download/1.7.7/ttyd.x86_64
const ttydRelease = "1.7.7"

// ttydSHA256 is the ttyd.x86_64 line of that release's SHA256SUMS
// (https://github.com/tsl0922/ttyd/releases/download/1.7.7/SHA256SUMS),
// checked against the downloaded asset.
const ttydSHA256 = "8a217c968aba172e0dbf3f34447218dc015bc4d5e59bf51db2f2cd12b7be4f55"

// ttydVersionLine is the stdout of `ttyd --version` for that asset. The
// published binary was built from commit 40e79c7, which ttyd appends, so
// the line is not "ttyd version 1.7.7" alone.
const ttydVersionLine = "ttyd version 1.7.7-40e79c7"

// ttydInstall downloads the pinned x86_64 binary, checks its sha256, and
// installs it to /usr/local/bin/ttyd. $1 is the release tag, $2 the sha256,
// $3 the exact --version line.
const ttydInstall = `set -eu
rel=$1
sum=$2
want=$3
arch=$(uname -m)
if [ "$arch" != x86_64 ]; then
  printf 'ttyd %s is published here for x86_64; this host is %s\n' "$rel" "$arch" >&2
  exit 1
fi
dest=/usr/local/bin/ttyd
url="https://github.com/tsl0922/ttyd/releases/download/${rel}/ttyd.x86_64"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/ttyd" "$url"
printf '%s  %s\n' "$sum" "$tmp/ttyd" | sha256sum -c -
install -m 0755 "$tmp/ttyd" "$dest"
"$dest" --version | grep -qx "$want"
`

// Term installs the terminal toolchain, user paul, passwordless sudo, and pinned ttyd (Fedora).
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
// ttyd is not a Fedora package. The pinned upstream x86_64 binary is
// installed to /usr/local/bin/ttyd after its sha256 matches the published
// release, and skipped when --version already reports that build.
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
	dir := EnsureDir("/usr/local/bin", RootOwned)
	Command("sh", List("-c", ttydInstall, "sh", ttydRelease, ttydSHA256, ttydVersionLine),
		Unless("sh", List("-c", `dest=/usr/local/bin/ttyd; "$dest" --version 2>/dev/null | grep -qx "$1"`, "sh", ttydVersionLine)),
		DependsOn(dir, pkgs),
		WithName("ttyd-install"))
}
