package cluster

import "git.buetow.org/conf/gonf/freebsd"

// Per-host vm-bhyve guests of the f-hosts (task ek2), attached in
// registerFreeBSD. The values are the live ones of 2026-09-25, except
// autostart: since f3sctl v0.12.0 (task gl4) the k3s hosts f0 and f1 do not
// autostart their guests (r0, r1). f3sctl
// starts them with its agent's vm-start verb on every wake, except
// `f3sctl power hosts on`, which brings the hosts up without Kubernetes;
// `f3sctl power vms on` starts them later. A k3s host rebooted by hand
// therefore comes back with its guest off. The blog's memory=14G for r0-r2 is outdated; they run with
// 12G. f3's rocky was installed with 14G and graphics_wait="no"; it keeps
// graphics_wait, but its memory was later reduced by hand to 12G, and the
// inventory follows that live value (task k74, 2026-11-13) instead of
// growing the guest back on its next vm stop/start. f0's stopped fedora VM
// and f3's stopped freebsd test VM are left unmanaged (and not
// autostarted); see freebsd.Bhyve.
//
// r2 moved from f2 to f3 on 2026-12-25 because f2 was removed from the cluster
// due to a hardware defect. On f3 it is called "r2", as "rocky" was taken by the
// plain VM, and it autostarts, because f3sctl's vm-start only knows the name
// "rocky": f3 is marked guest_autostart in gonf/netbsd/assets/controller.json,
// so f3sctl never sends it there. The plain rocky VM does not autostart any
// more: f3 has 16G, so the two 12G guests must never run together. To use
// rocky.lan, stop r2 first ("vm stop r2", then "vm start rocky") and start r2
// again afterwards. f2 keeps no guest; its old r2 config is parked under
// another name so that no second r2 (same MAC, address and etcd identity) can
// start.
var (
	k3sBhyve = freebsd.BhyveHost{Guests: []freebsd.BhyveGuest{
		{Name: "rocky", CPU: "4", Memory: "12G", Autostart: false},
	}}
	f2Bhyve = freebsd.BhyveHost{}
	f3Bhyve = freebsd.BhyveHost{Guests: []freebsd.BhyveGuest{
		{Name: "r2", CPU: "4", Memory: "12G", Autostart: true},
		{Name: "rocky", CPU: "4", Memory: "12G", GraphicsWait: "no", Autostart: false},
	}}
)
