package rocky

import (
	"fmt"
	"net/netip"
	"strings"

	. "github.com/snonux/gonf/api"

	"github.com/snonux/conf/gonf/paths"
)

// Aux applies host-local settings that are kept in gonf secrets
// (pis/<host>/aux/...), not in this public repository. Only hosts marked
// StatusHost.Aux have them, and for those they are required. The same
// secrets also extend the Pi-hole compose file and the f3s_guard candidate
// (package pihole).
//
// Order on a host: stage, apply and confirm the guard (pihole_firewall_stage,
// f3s-firewall), then Listen, then the Pi-hole compose file, then Address.
// Address refuses unless the guard is confirmed and the listeners are in
// place. Listen and Address are Operational: run them by name, with the
// rollback steps of the private plan at hand. Rollback goes the other way
// round: the address first (see Address).
//
// The service on the extra address (Account, Receiver, Service, Selftest,
// Checks in auxservice.go) is routine and joins the rocky aggregate.
//
// Register with OnCluster(cluster.NameRockyPis); every member needs StatusHost.
type Aux struct {
	RequiresRoot
}

const (
	auxSysctl = "/etc/sysctl.d/90-aux-bind.conf"
	auxSSHD   = "/etc/ssh/sshd_config.d/10-aux-listen.conf"
)

// AuxSecret returns a host-local value for a host marked Aux, and false for
// every other host. For a marked host a missing secret fails the recording
// (MustSecret): a controller without the git-ignored files, such as a second
// worktree or a fresh clone, must not quietly deploy the defaults.
func AuxSecret(host string, h StatusHost, name string) (string, bool) {
	if !h.Aux {
		return "", false
	}
	return MustSecret(paths.PiAuxSecret(host, name)), true
}

// AuxAddress returns the host's extra address. A value that is not a single
// IPv4 address is refused as a declaration error.
func AuxAddress(host string, h StatusHost) (string, bool) {
	raw, ok := AuxSecret(host, h, "address")
	if !ok {
		return "", false
	}
	a, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !a.Is4() {
		Refuse("Command", "aux-address", fmt.Errorf("pis/%s/aux/address is not one IPv4 address", host))
		return "", false
	}
	return a.String(), true
}

// auxSSHDCheck validates a candidate drop-in together with the live sshd
// configuration: it copies the main file and the existing drop-ins to a
// temporary directory, points the main file's Include there, adds the
// candidate and runs sshd -t on the copy. A failed check keeps the file and
// sshd unchanged, so a later reboot cannot start sshd with it. It does not
// catch a mistyped ListenAddress: with ip_nonlocal_bind, any address binds.
const auxSSHDCheck = `d=$(mktemp -d); trap 'rm -rf "$d"' EXIT
sed "s#^Include /etc/ssh/sshd_config.d/\*\.conf#Include $d/*.conf#" /etc/ssh/sshd_config > "$d/main"
grep -q "^Include $d/" "$d/main"
for f in /etc/ssh/sshd_config.d/*.conf; do [ "$f" = ` + auxSSHD + ` ] || cp "$f" "$d/"; done
cp "$1" "$d/10-aux-listen.conf"
/usr/sbin/sshd -t -f "$d/main"`

// OptsListen keeps sshd changes out of routine runs.
func (Aux) OptsListen() TaskOptions {
	return TaskOptions{Operational()}
}

// Listen lets services bind to addresses that are not configured yet, and
// restricts sshd to the addresses in the host's secret.
//
// Listen installs a sysctl file with ip_nonlocal_bind for IPv4 and IPv6, so
// sshd and others can bind specific addresses at boot before NetworkManager
// has configured them (or while IPv6 DAD runs). The sshd drop-in comes from
// pis/<host>/aux/sshd.conf; it is checked with the live configuration
// before it is installed, and sshd restarts only after "sshd -t" passed.
// Arm a rollback timer before running it.
func (Aux) Listen() {
	EachHostNamed(func(host string, h StatusHost) {
		conf, ok := AuxSecret(host, h, "sshd.conf")
		if !ok {
			return
		}
		sysctl := File(auxSysctl, WithContent("net.ipv4.ip_nonlocal_bind = 1\nnet.ipv6.ip_nonlocal_bind = 1\n"), RootOwned)
		Sh("sysctl -p "+auxSysctl, OnChange(sysctl))
		dropIn := File(auxSSHD, WithContent(conf), RootPrivate, DependsOn(sysctl),
			WithValidation("sh", List("-ec", auxSSHDCheck, "sshd-check", CandidatePath)))
		Sh("sh -ec '/usr/sbin/sshd -t && systemctl restart sshd'", OnChange(dropIn))
	})
}

// auxAddressPresent succeeds when the address is configured now and in the
// active eth0 profile.
const auxAddressPresent = `a=$1
ip -4 -o addr show dev eth0 | grep -q " $a/32 " || exit 1
c=$(nmcli -t -f NAME,DEVICE con show --active | awk -F: '$2=="eth0"{print $1; exit}')
nmcli -g ipv4.addresses con show "$c" | tr ',' '\n' | tr -d ' ' | grep -qx "$a/32"`

// auxAddressAdd adds the address only when the guard rules for it are live
// AND confirmed (no apply pending, the drop in the boot policy, the boot
// service enabled), and only DNS and WireGuard still listen on all addresses.
// Otherwise a guard rollback or a reboot could leave the address up without
// its rules, or another service would answer on it. UDP sockets in the
// ephemeral range (dnsmasq's upstream queries) are not listeners.
const auxAddressAdd = `a=$1
nft list table inet f3s_guard | grep -Eq "ip daddr $a .*drop$" || {
  echo "f3s_guard has no live drop rule for the address: stage and apply the guard first" >&2; exit 1; }
[ ! -e /var/lib/f3s-firewall/pending ] || { echo "a guard apply is pending: confirm it first" >&2; exit 1; }
grep -Eq "ip daddr $a .*drop$" /etc/f3s-firewall/confirmed.nft && systemctl is-enabled -q f3s-firewall || {
  echo "the drop rule for the address is not in the confirmed boot policy" >&2; exit 1; }
read -r lo hi < /proc/sys/net/ipv4/ip_local_port_range
wild=$(ss -tulnH | awk -v lo="$lo" -v hi="$hi" '{n=split($5,p,":"); port=p[n]; h=substr($5,1,length($5)-length(port)-1); sub(/%.*/,"",h)
  if (h!="0.0.0.0" && h!="*" && h!="[::]") next
  if ($1=="udp" && port+0>=lo && port+0<=hi) next
  print $1, port}' | sort -u | grep -vxE 'tcp 53|udp 53|udp 56709' || true)
[ -z "$wild" ] || { echo "still listening on all addresses: $(echo $wild)" >&2; exit 1; }
c=$(nmcli -t -f NAME,DEVICE con show --active | awk -F: '$2=="eth0"{print $1; exit}')
[ -n "$c" ] || { echo "no active connection on eth0" >&2; exit 1; }
nmcli -g ipv4.addresses con show "$c" | tr ',' '\n' | tr -d ' ' | grep -qx "$a/32" || nmcli con mod "$c" +ipv4.addresses "$a/32"
ip -4 -o addr show dev eth0 | grep -q " $a/32 " || ip addr add "$a/32" dev eth0`

// OptsAddress needs Listen and keeps the address out of routine runs.
func (Aux) OptsAddress() TaskOptions {
	return TaskOptions{Needs(Aux.Listen), Operational()}
}

// Address adds the extra address of the host's secret to eth0, now and in its profile.
//
// Address takes pis/<host>/aux/address and adds it as a /32 to the running
// eth0 and to the active NetworkManager profile, without reapplying the
// profile. It refuses unless the guard and the listeners are ready (see
// auxAddressAdd). It never removes an address: to roll back, first delete
// it from the device and the profile ("ip addr del A/32 dev eth0", "nmcli
// con mod <eth0 profile> -ipv4.addresses A/32"), then undo the other steps.
func (Aux) Address() {
	EachHostNamed(func(host string, h StatusHost) {
		addr, ok := AuxAddress(host, h)
		if !ok {
			return
		}
		Command("sh", List("-ec", auxAddressAdd, "aux-address", addr),
			Unless("sh", List("-c", auxAddressPresent, "aux-address", addr)),
			WithName("aux-address"))
	})
}
