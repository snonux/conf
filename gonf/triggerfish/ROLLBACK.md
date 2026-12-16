# Router rollback controller

**Current state (2026-11-11):** the live profile is `lab-final`
([j24 section](#j24-temporary-router-and-recovery-settings-retired-2026-11-11)).
This file is the dated record of every guarded change since the 2026-11-05
bootstrap. Statements below about retained old addresses, the `10.98.0.0/24`
recovery subnet, `192.168.11.2`, the k34 tunnel or the laptop's recovery
routes refer to their date. Those items are retired. The accepted deployment
is described in IQ `topics/infra/f3s/network/router/deployment.md`.
**g74 (2026-11-13):** the historical stage profiles (`shared-igc0`,
`wifi-prepare`, `wifi-first`, `post-rack`, `post-ap`, `final`,
`wifi-ipv6-uplink`) and the wg2 `vpn-bootstrap` trial
(`triggerfish_vpn_candidate`) are pruned from the renderer, the helper
(`profile_ok`, `wiring`, the vpn-bootstrap journal paths) and the fixture
suite, and their copies are gone from the router (IQ `CLEANUP.md` item 10a).
The stageable chain is `wifi-ipv6-nat66` → `camera-igc3` → `lab-igc1` →
`lab-final`, kept for the camera tasks. Sections below that stage the pruned
profiles are history; the fixture suite now runs its generic journal checks
on `wifi-ipv6-nat66`.

**Task 284 (2026-11-14):** wireguardmeshgenerator owns wg2 (router
`/etc/hostname.wg2`, laptop `/etc/wireguard/wg2.conf`, keys imported from
both, no rotation). Its generated `hostname.wg2` is byte-identical to the
live file, so the router was not changed. The secret copy
`gonf/secrets/triggerfish/hostname.wg2` and the `paths.TriggerfishSecret`
references below are history. A wg2 change on the router still goes
through this helper's guarded path, not the generator's `--install`.

The recovery controller and wg2 bootstrap were deployed on 2026-11-05.
Two unconfirmed 180-second trials expired through native root cron; fresh old-LAN
SSH verified restored/no-pending state and absence of wg2's file/interface.
The first acceptance attempt hit a startup handshake delay and was left
unconfirmed. After recreating only the controller's temporary wg2, a new
post-activation handshake and held fresh old/VPN SSH receipts passed; token
`t14-vpn-accept2-20261105` was confirmed. Final fresh old/VPN reconnects passed.
The router-only `shared-igc0` profile subsequently passed a 300-second native
cron-expiry trial (`t14-shared-expiry3-20261105`), including original static
addresses/routes, managed SLAAC ownership, PF rules/table presence, service and
resolver restoration. Distinct token `t14-shared-accept3-20261105` passed fresh
old/new/VPN socket proofs, DNS/ntpd resolution, public IPv4 egress and host-health
checks, then confirmation. No rollback is pending.

The laptop's root-private `/etc/wireguard/wg2.conf` is enabled through
`wg-quick@wg2`, with routes to the router VPN, lab, recovery and two Shelly
addresses. Its DNS, default routes, old management IPv4 and wg1 are unchanged.
The automatic upstream DHCPv6 host lease rotated during this session; it was
recorded separately from migration changes. The phone remains dormant.
The u14 timed and actual reboot canaries also passed, followed by a confirmed
default reapply (`u14-final-20261105`). Host renumbering, forwarded new-host NAT
and physical igc1 recovery remain later gates. No AP or cable changes occurred. Task l14 supplies
the recovery controller; t14/u14 own its bounded native deployment and proof.

Historical (pruned in g74; the secret copy was deleted in task 284):
`VPN.Candidate`, registered separately as an operational task, read the private
logical secret `paths.TriggerfishSecret("hostname.wg2")` and staged only
`router-profiles/vpn-bootstrap/hostname.wg2`. That candidate contained the router
10.99.0.1/24 address, UDP51822, one private key and distinct authenticated laptop
10.99.0.2/32 and reserved phone 10.99.0.3/32 peers. The phone remains dormant
until separately configured and tested. Keys and client configurations stay
outside Git; staging does not create an interface.

The `vpn-bootstrap` trial resolves the initial dependency on an already tested
wg2 before physical-profile activation. It uses this same journal, timer and
early boot hook, but snapshots only the absence of `/etc/hostname.wg2` and wg2.
Arming and activation refuse either pre-existing object. Activation installs
only that file and creates a trial-tagged wg2; physical interfaces, PF, services
and existing tunnels stay unchanged. Restoration removes only the introduced
file/interface; unexpected file drift or a foreign interface description refuses
destruction and leaves recovery pending. Boot restoration removes the pending
hostname file before netstart; the previous kernel's interface cannot survive
the reboot. Fresh `old` and `vpn` socket receipts plus controller transport
acceptance are required for confirmation. The VPN receipt requires server
10.99.0.1 and client 10.99.0.2. The laptop must also independently verify the
actual route and recent WireGuard handshake before setting service acceptance.

First exercise expiry, fresh old-LAN reconnect and wg2 removal, then repeat and
confirm with measured receipts. Only an accepted bootstrap can supply the real
wg2 readiness dependency for `shared-igc0`. A disposable fixture exercises the
boot-file restore; it does not establish actual reboot recovery. Keep such
unperformed acceptance explicitly recorded.

## Bounded bootstrap execution plan

This was the review boundary before live Setup. Use distinct tokens and
`window_seconds:180` for both trials. Do not write physical-profile readiness
or activate a physical profile during this bootstrap. Reuse the protected
prepared keys; never render the hostname candidate or client private key to a
terminal/log. Keep the phone peer dormant.

1. Establish a fresh authenticated SSH connection to literal `192.168.1.2`
   with port 22 and multiplexing disabled. Recheck old `.1.2` and `.11.2`, wg2
   file/interface absence, no pending journal, active cron, the native rc hook
   anchor and no controller overlap with `10.99.0.0/24`. Capture controller
   addresses/routes, existing wg1, DNS and default route as the comparison
   baseline. Verify the trusted router host key against the existing old-LAN
   identity; use that same identity via `HostKeyAlias=192.168.1.2` for VPN SSH.
2. Through gonf push with `-privilege=doas`, explicit `-p 22` and disabled
   multiplexing, run `triggerfish_rollback_setup` then
   `triggerfish_vpn_candidate`. Setup changes only recovery machinery (helper,
   early rc hook and cron); candidate staging creates no interface. Verify
   the installed helper syntax, hook position and root cron before arming.
3. Supply nonsecret `GONF_ROUTER_TRIAL` JSON for the expiry token/profile/window;
   run `triggerfish_rollback_stage`, inspect its inactive digest/status, then
   `triggerfish_rollback_arm`. Verify the pending marker and persisted deadline
   before `triggerfish_rollback_activate`. The stage prerequisites restage
   inactive physical candidates only; they do not activate those profiles.
4. Bring up the prepared controller wg2 with only the temporary
   `10.99.0.1/32` route needed for this bootstrap. Preserve controller DNS,
   default route and wg1. Within the deadline, measure a recent authenticated
   handshake, route selection/source `10.99.0.2`, and fresh SSH connections
   to both `192.168.1.2` and `10.99.0.1`. Keep those sessions held while their
   measured tuples are recorded by the gonf proof task if time permits.
5. Deliberately omit confirmation. Allow cron to expire the router trial
   (180 seconds plus at most 60 seconds tick granularity). Establish fresh
   old-LAN SSH; require restored/no-pending status and absence of both
   `/etc/hostname.wg2` and runtime wg2. Compare old aliases and physical/PF/
   service state to the baseline. Stop if any required check fails.
6. Restage with the distinct acceptance token, arm, verify deadline and
   activate. Recheck handshake/route and hold two fresh old/VPN SSH sessions.
   Feed each session's measured `SSH_CONNECTION` tuple and `proof_role` to
   `triggerfish_rollback_proof` through gonf while that socket remains open.
   Only after transport and baseline comparisons pass, set
   `services_verified:true` and run `triggerfish_rollback_confirm` before
   expiry. Require confirmed/no-pending status and fresh old/VPN reconnects.

On an interruption or failed transport check, leave confirmation unset and
observe automatic expiry through a new old-LAN session. Revert only the
introduced controller wg2 when abandoning the bootstrap. Actual reboot
recovery and igc1 physical recovery remain unproved by this experiment.
The full shared profile still requires the separately reviewed armed
resolver/resolvd transition recorded in IQ HANDOFF before activation.

## Router reboot canary (u14; verified 2026-11-05)

The sequence below completed natively. `u14-expiry-20261105` removed its alias
and comment through root cron. `u14-reboot-20261105` rebooted with an 1800-second
deadline; a changed boot time and `restored-at-boot` were observed before that
deadline, with no pending rollback. Protected file hashes/modes, static routes,
IPv6 policy, PF policy/named tables/contents and service state matched the
accepted baseline. Fresh old/new/VPN SSH, DNS and public IPv4 passed. The final
default reapply was confirmed and contains no canary artifacts. Kubernetes,
NFS and Gogios remained healthy. This does not establish any physical igc1 path.

The fixed temporary address `10.20.0.254/24` is reserved for this router-only
test, outside all planned host/JetKVM addresses and DHCP bindings. Explicit
`boot_canary:true` in a `shared-igc0` trial adds that alias and an ntpd comment
to the inactive candidate. Other profiles and default input never add them.
Every rendered lab hostname file also explicitly disables IPv6 autoconfiguration
and temporary addressing, preserving the accepted runtime policy across boot.
Since i44 these are two lines, `inet6 -autoconf` and `inet6 -temporary`:
netstart(8) reads a third word of an `inet6` line as a prefix length, so the
former single line ran `ifconfig igc0 inet6 -autoconf prefixlen -temporary`
at boot. Stage refuses the joined line.

`RebootCanary` is Operational and refuses default/other-profile input. The
single recovery helper additionally requires an active unconfirmed canary,
unchanged live/candidate files, intact snapshot, more than five minutes left,
active cron, empty captured dynamic PF tables, and currently established
old/new/VPN proof sockets. It refuses queued/running upgrades. Only then does
it request a normal reboot, leaving the pending marker intact.

The reviewed live plan must complete these steps before claiming boot recovery:

1. Verify old/new/VPN access, confirmed shared state, unused reserved alias,
   current host/service health, empty dynamic PF tables, no queued/running
   upgrade, and the native mount/rc anchors. `/etc/gonf` is on root and local
   `/usr` mounts before the hook on this host; the hook tools are available.
2. Stage/arm the ordinary updated shared profile through gonf under a fresh
   300-second token. Verify its explicit persistent IPv6 policy, fresh held
   old/new/VPN sockets, DNS/egress and existing health, then confirm. No host
   addresses or production cabling change.
3. Capture that accepted baseline. Stage a distinct 180-second shared trial
   with `boot_canary:true`, bind readiness to its frozen digest, arm and
   activate. Prove the extra address and comment really exist in live and
   persistent state, along with fresh old/new/VPN access and service health.
   Deliberately omit confirmation. Native cron must remove the canary and
   restore the accepted baseline; require fresh reconnects and no pending state.
4. Repeat the canary with a distinct token and 1800-second window. Hold three
   fresh authenticated sessions while recording their socket proofs. Recheck
   live canary files, baseline boot time and recovery deadline, then invoke
   `triggerfish_rollback_reboot_canary` through gonf. A disconnected command
   alone is not reboot or recovery evidence.
5. Reconnect through old LAN, then wg2 with a new handshake. Require a changed
   native boot time, `restored-at-boot` with no pending rollback **before** the
   original deadline, absent canary alias/comment, exact accepted persistent
   file hashes/static addresses/routes/PF tables, intended IPv6 policy and
   service state. Check router IPv4 egress and existing cluster/storage/monitoring.
   wg2 keys/peers remain unchanged. The router-local recovery gateway does not
   prove a physical igc1 path.
6. Reapply the default profile under another guarded trial and confirm only
   after fresh old/new/VPN and service checks. End confirmed/no-pending with
   no canary artifacts; the normal aggregate still excludes Operational tasks.

The disposable native fixture mocks shutdown and mutation commands and tests
reboot refusal/guard logic plus file restoration. It cannot prove a real reboot.
Native evidence is retained privately under the t14/u14 preparation state;
the fixture remains only a guard/logic test and never requests a real reboot.

## Shared-profile resolver transaction and acceptance plan

Physical profiles snapshot `/etc/resolv.conf` (including absence and mode),
resolvd runtime flags/running state, and persistent rc.conf.local before arming.
Symlinks, including dangling symlinks, refuse before any pending marker.
Activation stops resolvd with the other owned services, disables it persistently,
starts the configured Unbound, atomically switches the router resolver to only
`nameserver 127.0.0.1`, and then starts ntpd. Bootstrap never enters this branch.
Restore uses saved runtime flags when restarting resolvd, restores persistent
flag drift afterward, then restores exact resolver-file bytes/mode after any
service-generated rewrite. The early boot hook clears cached `resolvd_flags`
before reparsing restored rc configuration. Setup upgrades the exact previous
bootstrap hook only with no pending trial; altered hook blocks refuse.

The reviewed router-only `shared-igc0` activation sequence is:

1. Recheck fresh old/VPN SSH, confirmed/no-pending bootstrap, handshake,
   controller route and unchanged physical cabling. Capture router running and
   persistent address/route, PF, forwarding, DNS and service state. Recheck
   controller DNS/default/wg1 and host/service health (including documented
   pre-existing exceptions). Inspect ARP/host/controller inventory for `.11.2`
   clients and new-prefix collisions; retain `.11.2`. Review r14 dependencies
   specifically for router-only staging: all production hosts/services still
   use their old addresses/routes, no endpoint or service bind is promoted,
   and TemporaryFlows remains empty. Any discovered dependency blocks readiness
   until resolved; preparation tasks alone are not runtime acceptance.
2. Through gonf, install the reviewed updated helper/hook with Setup; verify
   native syntax, exact early hook and root cron. Stage `shared-igc0` with a
   new token and a 300-second window. Obtain its frozen digest. Only after the
   preceding measured inventory/dependency review, use gonf Readiness with
   that exact digest and explicit reviewed assertion. Arm; inspect persisted
   deadline/pending state before activation. No DHCP offers on shared igc0.
3. Keep the existing controller VPN `/32`; temporarily add only
   `10.20.0.1/32` to this peer's AllowedIPs and controller route for new-gateway
   SSH via source `10.99.0.2`. Preserve controller old IP, DNS/default/wg1.
   Activate through gonf. Check expected old/provisioning/zone aliases on igc0,
   local ULA only, no native IPv6 default/autoconfiguration, recovery prefix
   on igc1 without overlap, IPv4 forwarding on/IPv6 forwarding off, loaded PF
   policy, running Unbound/ntpd and stopped/disabled resolvd/dhcpd/rad.
4. Before confirmation, prove fresh held old `.1.2` and new `10.20.0.1` SSH
   (new via the authenticated VPN), plus fresh `10.99.0.1` SSH. Verify selected
   routes/sources and post-activation handshake. Use native system resolution
   for public A records including `pool.ntp.org`, direct local-Unbound queries,
   ntpd peer resolution and the router's public IPv4 egress. Assert resolver
   file is localhost-only and controller DNS/default/wg1 remain unchanged.
   Compare existing host/k3s/storage/monitoring reachability to the baseline.
5. First leave confirmation unset and observe native cron expiry. Fresh old
   and VPN reconnects must show restored/no-pending state, original static
   addresses/routes/PF/forwarding/services, native SLAAC ownership and managed
   prefixes with live lifetimes (privacy suffixes may rotate), and exact saved resolver file/
   persistent flags with original resolvd runtime state. wg2 must survive this
   physical-profile restore. Remove only the temporary new-gateway `/32`
   controller route/AllowedIP after the experiment.
6. If expiry passes, repeat with a distinct token/frozen digest/readiness.
   Repeat the preceding checks; record held old/new socket receipts through
   gonf Proof, then set service acceptance and Confirm before expiry. Recheck
   fresh old/new/VPN access and no-pending state afterward. Leave host aliases,
   canonical DNS, service binds and mesh endpoints for their own guarded steps.

This router-only acceptance does not establish same-interface forwarding/NAT
from a migrated lab client, application ACLs for new sources, actual boot
recovery, physical isolation, phone transport or igc1 cable recovery. Those
require their own bounded canary/native or physical gates before relying on
them. No cable action belongs in this transaction.

Register `Rollback{}` with prefix `triggerfish_rollback_` on the triggerfish
cluster, and attach `RouterTrial{}` to its inventory. All methods are operational;
no normal aggregate selects them. Empty trial data refuses stage/arm/activation.
`Setup` installs `/etc/gonf/router-rollback`, an early `/etc/rc` hook and the
root cron job. It refuses replacement while a trial is pending. The hook is
inserted after local filesystems/root become writable and before sysctl, PF or
network startup. It restores files and explicitly clears/reparses cached rc
service variables. `rc.local` and `rc.firsttime` are too late for this contract.
The native anchor is checked each time; an upstream rc change must be reviewed.

The controller entrypoint parses `GONF_ROUTER_TRIAL` with `TrialFromEnvironment` before
registering inventory. Input is nonsecret JSON; missing input keeps the zero
default, while unknown fields, trailing data and invalid profile/token/window or
proof tuples return a payload-free error. The composition root supplies that
value through `RegisterWithRouterTrial`; ordinary `Register` stays unchanged.
`triggerfish_vpn_candidate` stages the private bootstrap input separately;
neither ordinary registration nor a routine aggregate activates a trial.
For example, a trial starts with `{"profile":"vpn-bootstrap","token":"t14-vpn-expiry-20261104","window_seconds":180}`.
Proof calls add `proof_role` and the measured `ssh_connection` from a fresh held
session. Confirmation sets `services_verified` only after controller checks.

`Stage` accepts `shared-igc0`, `post-rack` or `post-ap`, freezes its files and
validates PF, Unbound and ntpd natively. Enabled DHCP uses OpenBSD's actual
`dhcpd -n -c FILE` syntax. Hostname input accepts only the renderer's address/up
vocabulary and rejects commands/autoconfiguration. Final address retirement is
not supported here. No stage operation changes live addresses or services.

`Arm` requires the stage's token/profile/window (180–1800 seconds), active root
cron, the checked boot hook, a real provisioned/running wg2 and reviewed dependency
input. It saves running addresses, physical gateway routes, forwarding sysctls,
PF rules/tables/enabled state, service runtime flags/running state, and persistent
files separately. `/etc/gonf/router-owner` transfers ownership away from legacy
`Base.Network` and remains after restore/confirmation. That legacy method was
operational and refused any invocation while this marker existed; j24 removed
it (and its `assets/pf.conf`), so only router-rollback writes the network
configuration and routine reapply cannot overwrite a restored profile.

Readiness is machine input from the later dependency/VPN workflow, not another
human gate. That workflow installs a root-owned mode-600 file at
`/etc/gonf/router-readiness/PROFILE` with exactly these lines:

```
candidate-sha256=THE_DIGEST_RETURNED_BY_STAGE
provisioning-clients=captured-inventory-no-known-clients
dependencies=r14-reviewed-current-stage-only
wg2=provisioned-and-tested
old-management=fresh-authenticated
current-cabling=PROFILE
```

`Rollback.Readiness` writes this receipt only with explicit `readiness_reviewed`
and `candidate_sha256` input. That assertion means the controller has measured
the accepted wg2 transport, fresh old management, captured provisioning-client
inventory and dependencies for this precise stage. "No known clients" is bounded
by the captured host/controller/ARP inventory; it is not proof about unseen
devices. Keep .11.2 and revisit readiness if any client/dependency is discovered.

Do not create readiness with unresolved clients/dependencies in the inventory. The receipt
binds the exact frozen candidate; it does not discover dependencies or claim
they have passed. The controller never copies a wg2 template, creates a key, or
alters wg0/wg1/wg2. Missing real-form wg2 private/two peer keys or a running
10.99.0.1 gateway refuse arm/activation. The VPN workflow must verify identities,
AllowedIPs, handshake and recovery routing before supplying readiness.

`Activate` requires an unexpired armed trial and rechecks the timer/readiness.
It marks the journal before its first write. Prefixes are removed before they
move between physical ports; 192.168.1.2 remains on igc0 and existing 10.98.0.1
stays on igc1. It stops/changes only dhcpd, unbound, ntpd, rad and resolvd, preserves
unrelated sysctl keys, and binds Unbound at native
`/var/unbound/etc/unbound.conf`. It flushes PF states when switching policy so
old states cannot bypass new rules. Fresh connections are required afterwards.
An interrupted or partially failed activation remains pending for the timer.

The root cron `tick` restores expired trials independently of SSH, within one
minute of the persisted deadline. It can terminate an overrun activation before
restoring. A reboot with any pending marker immediately restores persisted
files before networking starts, regardless of the deadline. Explicit `Restore`
launches a detached attempt, writing a root-private
`/etc/gonf/router-restore.log`, so PF reload cannot terminate its delivering
SSH session and the recovery attempt together. Require restored/no-pending
`Status`; launch success alone does not prove completion. Failed attempts keep
the journal armed for cron, and can be repeated.
If a later inactive stage refused before arming, `RestorePrevious` can name
the previous restored trial token. It verifies the snapshot, archives the
inactive stage, and queues that original restore; it refuses a pending or
confirmed previous transaction. It never constructs a replacement baseline
from the partially restored live state.
It recreates only the physical interfaces/routes it owns; no global route flush
or tunnel reconfiguration occurs. Gateway restoration accepts an already exact
route, including one recreated by SLAAC between checking and adding it; a failed
add without that exact route still refuses. Runtime/persistent address drift is preserved
separately instead of assuming saved hostname files reproduce runtime state.
Post-rack restore retains the saved igc1 recovery address and its PF permissions.
The ownership marker remains so normal reapply cannot undo recovery.

After automated fresh authenticated connections, supply `ProofRole` (`old`,
`new`, or `recovery`) and that remote session's `SSHConnection` four-tuple in
`RouterTrial`, then invoke `Proof`. The helper checks the actual established
socket and rejects tuples present before activation. Old/new proof addresses
are 192.168.1.2 and 10.20.0.1; post-rack/post-AP also need 10.98.0.1
(`recovery_proof_profile`). wifi-prepare, wifi-first and the o34/g24 profiles
keep the lab on the shared igc0, so old/new receipts prove the path they change;
the igc1 recovery path is proven before the rack moves. After the
existing controller's service checks pass, set `ServicesVerified=true` and invoke
`Confirm` with the same token. No extra human approval is introduced. Confirmation
cancels the pending restore; it does not retire old/recovery addresses.

PF anchors and unrecognized runtime-only tables are refused before arming:
their independent loaders are outside this recovery controller. The narrow
exception is an optimizer-shaped `__automatic_HEX_NUMBER` table that is const
and referenced by a running rule. Its captured contents become an explicit
const declaration in the saved runtime rules, which are parsed natively before
arming. Mutable or unreferenced lookalikes refuse. Across a cold boot, acceptance
compares these internal tables by contents and rule references; their opaque
names can change. Named table identity and contents remain exact.
Profiles use the global floating state policy
and only loopback skip; unexpected persistent if-bound policy or skipped physical
interfaces also refuse. Per-rule `keep state (if-bound)` (lab-final since l24)
is part of the loaded rules, so `pfctl -sr` carries it into the snapshot. Table declarations come from the saved parsed file,
while dynamic contents and live rules are captured separately. Restore also
removes persistent tables introduced by the frozen candidate but absent from
the snapshot; reloading old rules alone leaves those tables in the kernel.
Unfamiliar table names refuse cleanup: the refusal starts the snapshot's
running services again and records the table, and the timer then waits
(no further stop of DNS and DHCP) until that table is gone. IPv6 recovery
restores captured static addresses/prefix lengths and both autoconfiguration/
temporary-address policy flags, in one ifconfig call (enabling autoconf
turns temporary addressing back on). Originally disabled physical IPv6 families are
disabled again, removing trial-introduced link-local addresses. Captured SLAAC
addresses are never recreated as static aliases: after restoring PF, native
solicitation must recover their managed /64 prefixes with positive lifetimes
within ten seconds. Privacy suffixes may rotate. Activation disables both
autoconfiguration policies, drains in-flight proposals within a bounded loop
and refuses unexpected remaining IPv6 addresses before acceptance.
The timed and actual reboot canaries passed as recorded above. Physical
recovery remains a later gate; offline fixtures cannot establish it.

`checks/rollback.ksh CONTROLLER PROFILE_DIRECTORY NAT66_EGRESS_HELPER` runs on OpenBSD under root
using a disposable rewritten filesystem and mocked mutation commands. It uses
real configuration parsers and covers missing readiness/keys, changed candidate,
template rejection, partial failure, timed restore, idempotence, drift, fresh
socket confirmation, cached boot flags and retained igc1 recovery. Native syntax
and fixture success are preparation evidence, not a deployed timer/reboot test.

During v14 native host testing on 2026-11-05, the first forwarded wg2 SYN
was rejected by the router's egress default block despite matching its ingress
permit. Profiles now tag only explicitly permitted transit with `gonf_transit`
and allow IPv4 egress carrying that internal tag, following OpenBSD's
[packet-tagging pattern](https://man.openbsd.org/pf.conf.5#tag).
Ingress source/interface/port restrictions and the default block remain.
No NAT is added between wg2 and the lab. All four candidate PF files passed
native parsing. The corrected shared profile was separately accepted through
the guarded gonf journal (`v14-transit-20261105`), with fresh old/new/VPN SSH,
DNS, NTP, public IPv4 and protected file/service/controller checks. Against
an absent lab canary, TCP22 proceeded to neighbor resolution while TCP23
received immediate block-return. A subsequent f3 retry established fresh SSH through wg2 from 10.99.0.2
to 10.20.0.133:22. Full host timed/boot recovery remains v14 acceptance;
the initial absent-destination probe alone did not establish it.

## o34 IPv6 stages (NAT66 for Wi-Fi)

The CPE delegates no prefix (DHCPv6 IA_PD answers NoPrefixAvail), so Wi-Fi
IPv6 uses NAT66. Two stageable profiles share the wifi-first wiring:

- `wifi-ipv6-uplink`: igc0 `inet6 autoconf -temporary` (one stable RFC 7217
  address and the IPv6 default via the CPE), router-originated IPv6 only,
  `ip6.forwarding=0`, Wi-Fi unchanged.
- `wifi-ipv6-nat66`: adds `fd02:ca0b:f1cb:30::1/64` on igc2, `/etc/rad.conf`
  for igc2 only, `rad` enabled, `ip6.forwarding=1` and
  `match out on igc0 ... nat-to <nat66_egress>`, placed before every quick
  uplink rule (a quick rule ends evaluation, so a later match never
  translates; live trial `o34-nat66-20261109-b` showed exactly that, and
  Stage now refuses such an order).

`nat-to (igc0)` is deliberately not used: a dynamic interface pool
round-robins over every non-link-local igc0 address, including the lab ULA.
`triggerfish_nat66_egress` installs `/etc/gonf/nat66-egress` and a per-minute
root cron job that keeps `<nat66_egress>` at exactly ONE address, because a
table pool also round-robins: of igc0's stable slaacd GUAs (not temporary,
deprecated, tentative, duplicated or detached) the one with the longest valid
lifetime, then preferred lifetime, then the lowest address. After a CPE
renumbering only the new prefix is refreshed, so it wins at the first RA that
announces it, even without a deprecating announcement for the old one. The
helper acts only while the loaded rules contain `nat-to <nat66_egress>`, and
only while holding the journal lock `/etc/gonf/router-lock` (it skips the run
if a rollback operation holds it). Every journal operation, including the
cron `tick`, waits up to 5 s for a live holder; `tick` terminates only an
overrun `router-rollback activate` and otherwise waits, so an expired trial
is restored even when the helper runs in the same minute. A lock whose pid
is not written yet counts as busy and is removed only when over a minute old
(owner died between mkdir and the write). A `persist` table outlives a reload that no longer declares it, so
activation of a profile without NAT66 kills an orphan `<nat66_egress>`;
restore removes the candidate's table as before. Without that, the next
snapshot would refuse the runtime-only table. Arm refuses the NAT66 profile
without the helper. Failures go to syslog (`nat66-egress`, daemon.err).

The helper validates placement (SLAAC only on igc0, Wi-Fi ULA only on igc2,
rad only for igc2, forwarding only for NAT66, the egress table present).
Uplink RAs are accepted only from the CPE's `fe80::1`; other RAs on igc0 are a
logged drop. A host on the shared igc0 wire can still spoof that address.
Activation enables forwarding only after the candidate PF, solicits on igc0
after that PF admits RAs, and starts rad last. Acceptance admits stable
slaacd addresses only where the candidate enables SLAAC; temporary addresses
or the temporary flag refuse. `/etc/rad.conf` joined the owned file set: timed
and boot restoration remove it, and runtime restoration stops rad, restores
forwarding, drops the Wi-Fi IPv6 family and relearns a saved SLAAC prefix
(restoring to the uplink stage). A snapshot taken before rad.conf ownership
still restores candidates without rad.conf and refuses a NAT66 candidate.
The fixed reboot canary is also accepted for `wifi-ipv6-nat66`, so its
persistence can be proven across a real reboot. Fixture coverage lives in
`checks/rollback.ksh` (stage refusals, temporary-address refusal, ordering,
timed/boot/legacy restoration, canary).

## p34 Shelly HTTPS (TCP443 only)

The Shelly plugs serve native HTTPS with private-CA certificates (IQ
`hosts/shelly-plug.md`). Every controller verifies them: f3sctl on pi0/pi1 and
the laptop, and the f0-f3 boot-fan helper. Since 2026-11-09 every profile
permits only `port 443` for exactly the existing controller pairs
(`shellyControllerRules` in `profiles.go`): pi0/pi1 to both plugs, f0-f3 to
the fans plug, and laptop wg2 `10.99.0.2` to both. TCP80 is gone.

pfctl merges the fans-plug sources into `__automatic_*` tables. Verify loaded
rules by expanding those tables, and compare rulesets as multisets: difflib
re-emits unchanged rules when neighbouring lines go.

Trials:

- `p34-shelly443-20261109-a` added 443 next to 80 on `wifi-ipv6-nat66`.
- `p34-shelly-no80-20261109-b` removed 80 from the live `camera-igc3`. It was
  confirmed after 443 worked and 80 was refused from every caller, with pi2
  and f-host-to-AC refused, and the camera zone, NAT66 and Wi-Fi IPv4/IPv6
  unchanged.

## g24 camera port (camera-igc3)

`camera-igc3` (`camera.go`) is the live `wifi-ipv6-nat66` profile, p34
Shelly TCP443 permits included, with the camera zone moved to its own
port: `10.40.0.1/24` and its connected route leave igc0 for igc3, which stays
uncabled until the human camera gate (m24). Differences from NAT66, and
nothing else: the profile name in the PF and dhcpd.conf header comments and
its own `ACTIVATION.txt` review note; `hostname.igc0` loses the camera alias,
`hostname.igc3` gains it, PF names `cam_if = "igc3"` (anti-spoofing follows)
and adds

```
block drop in log quick on $cam_if
block drop out log quick on $cam_if
```

The catch-all `block return log all` already denies the zone; the quick
rules also beat non-quick permits without an interface (`pass out inet
tagged gonf_transit`) and give pflog a distinct rule. A later recorder or
update permit (l24/n24) must be a quick rule before them. `<outdoor>`
(10.40.0.11-14) is the static allocation, with no DHCP; PF loads an
unreferenced const table only once a rule uses it. `<recorders>` and
`<camera_updates>` stay empty and unreferenced: no NAT, internet, router
service, lab or Wi-Fi path, and no IPv6 (rad serves only igc2).

router-rollback checks the camera zone for every profile (`validate_camera`):
`10.40.0.1` on the port the PF macro names (`camera_port`: igc3 for
camera-igc3 and post-ap, igc0 for the other listed profiles; since i44 an
unlisted profile has no port and refuses), no `pass` rule and no translation
mentioning `$cam_if`, `10.40.`, `<outdoor>`, `<recorders>`,
`<camera_updates>` or the dedicated port, no `inet6` line on a dedicated
camera port, and the two deny lines for camera-igc3. Since i44 the rules are
read from `pfctl -o none -nvf` (see the i44 section), so every spelling of
the port counts, and the deny must precede every permit that can match it.
The existing zone check still refuses the prefix on two ports. Activation runs `ifconfig igc3 -inet6`
for a dedicated camera port (draining keeps link-local addresses), and
acceptance refuses any IPv6 on it, link-local included. Timed, boot and
forward restoration move the prefix back the same way it came: drained from
one port before it is added to the other. All other profiles render
byte-identical. Fixtures in `checks/rollback.ksh` cover the refusals (wrong
port, macro mismatch, both ports, NAT66 moving the cameras, permits by macro,
literal port or update table, NAT by source or table, missing deny, IPv6 line,
rad and DHCP on igc3), activation order, stray link-local removal, the
runtime IPv6 refusal, timed, boot and canary restoration and a forward NAT66
restage.

While igc3 has no carrier, the connected route `10.40.0/24` sits on igc3
with flags `Cn` (no `U`), and `route get 10.40.0.11` still resolves to igc3,
not the default route. A router-originated ping to 10.40.0.11 hit the
explicit deny (`block out on igc3`) in pflog; lab (pi0/pi1) and Wi-Fi SYNs
towards the zone were refused in on igc0/igc2 by the catch-all. Camera
traffic itself is untested until cameras exist.

Live 2026-11-09, under `live-rollout.lock`: trial `g24-camera-20261109-a`
(every staged profile equal to the local render, frozen PF diff exactly the
11 camera lines) was checked and confirmed with fresh old/new proofs via pi0
and VPN. A real reboot canary (`g24-camera-boot-20261109-b`) restored at boot
and brought the zone up on igc3 through netstart, then the plain profile was
reapplied and confirmed (`g24-camera-final-20261109-c`). IQ
`topics/infra/f3s/network/router/history/next-session.md`
holds the receipts.

## i44 hygiene: real-state comments, netstart policy lines, wiring checks

Rendered comments no longer call a profile inactive: the same bytes are the
staged candidate and, after a confirmed trial, the live `/etc/pf.conf`,
`/etc/dhcpd.conf` and `unbound.conf`. The pf.conf and dhcpd.conf headers
name the profile; the unbound.conf header says only that router-rollback
applies it, because that file is identical in every profile. The
dhcpd.conf header and `ACTIVATION.txt` state the stage's real DHCP role from
`dhcpInterfaces` (the source of `services.conf` too): no DHCP in shared-igc0
and wifi-prepare, igc2 from wifi-first on, igc1 (and igc2) after the rack
move. For `camera-igc3` only these three header comments changed.

The six migration stages render the local-only IPv6 policy as two lines
(see the boot canary section); the o34/g24 profiles keep the single uplink line
`inet6 autoconf -temporary`, which netstart passes verbatim. Activation issues
the same `ifconfig` calls netstart makes at boot.

Port wiring is a closed table in router-rollback (`wiring`, mirroring
`routerStages` (pruned in g74), `ipv6Stages` and `cameraStages`). Stage checks that each zone
gateway sits on its wiring port and that the zone's PF macro names the same
port: `10.20.0.1`/`lab_if` (with the lab ULA), `10.30.0.1`/`wifi_if` (igc2 from
wifi-prepare on) and `10.40.0.1`/`cam_if`. A profile missing from the table
refuses at stage and activation; `camera_port` no longer falls back to igc0.

The camera-zone checks read `pfctl -o none -nvf` instead of the file text.
With the optimizer off, pfctl expands macros and lists into one rule per
interface and address and keeps the file order; no address hides in an
`__automatic` table. A rule names the dedicated port when the port is a whole
word anywhere in it (`on igc3`, `{igc2,igc3}`, `(igc3:network)`, `(igc3)`).
For camera-igc3 both quick denies must come before every `pass` that could
match the port: a permit without an interface, with a negated one (`on !
igc0`) or an interface group (`on igc`, `on egress`) refuses when it precedes
them. The `$cam_if` macro text is still checked as well.

Fixtures in `checks/rollback.ksh` cover the wiring table (listed and unlisted
names), every rendered profile passing validation, Wi-Fi/lab/ULA placement
refusals, DHCP per stage, the joined, missing, duplicated and misplaced policy
lines, the camera spellings and orderings above (plus controls that must
pass), and wifi-prepare and wifi-first through the journal: activation
without DHCP, then with dhcpd on igc2, timed and boot restoration, confirmation
on old/new receipts, and post-rack refusing confirmation without the igc1
recovery receipt.

Live 2026-11-09, under `live-rollout.lock`: trial `i44-camera-reapply-20261109-a`
re-applied `camera-igc3` with the i44 render and helper. Stage (with Setup and
Candidates) left every staged profile equal to the local render and the
installed helper equal to the committed source; the frozen candidate differed
from the live files only in the three header comments. With the trial active,
the loaded PF rules were identical to before (optimizer table names
normalised) and the camera, NAT66, Wi-Fi IPv4/IPv6, Shelly 80/443 and lab
checks passed. It was confirmed with fresh old/new proofs via pi0 and VPN. No
reboot: no boot-time input of the live profile changed (hostname files,
sysctl, rc and the boot hook are byte-identical), and the six profiles with
the new policy lines are not live. Receipts: IQ
`topics/infra/f3s/network/router/history/next-session.md`.

## n44 Syncthing NodePort for the laptop (TCP32200)

Every profile adds one wg2 permit, next to the laptop's other lab permits:

```
pass in on wg2 inet proto tcp from 10.99.0.2 to { 10.20.0.120, 10.20.0.121, 10.20.0.122 } port 32200 tag gonf_transit keep state
```

It is the router layer of the laptop's direct Syncthing path
(`f3s/syncthing/README.md`). The r-node `f3s_guard` and NetworkPolicy
`syncthing-web` admit the same identity. TCP only, the three k3s nodes only,
no phone, no public NAT. pfctl expands the list into three rules (no
`__automatic` table).

Live 2026-11-09, under `live-rollout.lock`: trial
`n44-syncthing-32200-20261109-a` re-applied `camera-igc3`. Every staged
profile equalled the local render (gonf built from 73cd18b), and the frozen
candidate differed from the live files only in the two pf.conf lines. The
rollback fixture suite passed on the router against this render. With the
trial active, the loaded rules were the earlier rules plus exactly the three
expanded permits (multiset, nothing removed). The camera zone, NAT66, Wi-Fi
IPv4/IPv6, Shelly 443-only, DNS, wg2 and lab ULA checks all passed. The pod's
node answered TLS on 32200 (`CN=syncthing`), the other nodes dropped the dial
(Local NodePort), and 32201/6443 stayed refused. The trial was confirmed
with fresh old/new proofs via pi0 and VPN. No boot-time input changed, so
there was no reboot canary. Attempt 1 stopped at the k34 preflight before any
gonf call (router unchanged). Receipts:
`~/.local/state/conf/n44-syncthing-direct-20261109/` (`n44-*.json`,
`STEP-JOURNAL.md`).

## 0v4: JetKVM WebRTC UDP for the wg2 laptops (2026-12-09, live)

TCP 80/443 already reached the lab from earth/zen over wg2, so the JetKVM
web UI loaded, but the console stayed stuck: Pion's ICE uses ephemeral UDP
`1024:65535` on the device, and no wg2 UDP permit existed for those hosts.
Every profile gains a `<jetkvm>` table (the four DHCP reservations) and:

```
pass in on wg2 inet proto udp from { 10.99.0.2, 10.99.0.4 } to <jetkvm> port 1024:65535 tag gonf_transit keep state
```

Laptops only, the four JetKVM addresses only, no phone, no NAT, no change
to host guards (JetKVMs are not behind f3s_guard). Replies ride the
if-bound state. Offline: `checks/rollback.ksh` asserts the table and the
lab-final if-bound rule. Fixture suite green on the router; candidates
pushed (only `pf.conf` changed).

Live: guarded `lab-final` reapply, trial `0v4-jetkvm-20261209-b`, confirmed
2026-12-09 11:59Z. pi2's and r2's sshd accept the key and never open a
session (same hang from pi3 on the LAN, so not the router); by operator
decision pi3 replaced pi2 in the gateway sample, and pi2/r2 only had to show
the routed path (SSH banner). Every other gate and step check passed, plus a
new one: all four JetKVMs open the WebRTC `rpc` data channel from earth.
Trial `-a` showed the rule is what matters: the same probe connected while
it was live and timed out again after the timed restore. The laptop starts
the ICE checks: the JetKVMs' own checks to `10.99.0.x` still hit the default
block on igc1, which is fine, because the replies ride the laptop's state.
The probe had to keep the signaling websocket open: the device trickles its
candidates after the answer and drops the session when the websocket closes.
Receipts: `~/.local/state/conf/0v4-jetkvm-20261209/` (`trial-*.json`,
`jetkvm-probe-*.txt`, `gate-*`).

## zen-vpn: second laptop zen on wg2 (10.99.0.4), 2026-12-06

zen gets exactly earth's wg2 access. Every earth permit's source becomes
`{ 10.99.0.2, 10.99.0.4 }` (TCP 22/80/443, 2222 and Syncthing 32200 to lab
addresses, `10.99.0.1:22`), and the router DNS source set gains `.4`
(conf 9e5cd7d). `hostname.wg2` gets zen's peer (wireguardmeshgenerator
`access_networks.wg2`, keepalive 25), and `router-rollback` now expects
three peer keys; its fixture prints a third `wgpeer`. No NAT, no phone or
wg0 change.

Live 2026-12-06 under `live-rollout.lock`: `hostname.wg2` first, additively
(backup `/etc/hostname.wg2.bak-zen-20261206`, live == generator render, three
peers, earth's and the phone's handshakes kept). Then trial
`zen-vpn-20261206-a` re-applied `lab-final` (fixture suite green on the
router for both renders, candidate vs live exactly `pf.conf`, native
`pfctl -nf` accepted). GATE PASS; 135 pass rules all `(if-bound)`, 23
rules name `10.99.0.4` next to earth's unchanged 23, 12/12 fresh host SSH,
zen reached `10.99.0.1:22` and pinged f0 over wg2. Confirmed 08:18:55Z.
The host layers followed the same morning (conf 466cd7a): r0-r2 and
pi2/pi3 `f3s_guard` (`check/apply/confirm`), f1, f0, f2, f3 PF (guard dir
`/root/pf-zenvpn-rollback`), and the services/infra/kube-system
NetworkPolicy apps re-pinned to 466cd7a and synced (zen's wg0 `.208` next
to earth's `.200`, its wg2 `.4` in `syncthing-web`). Receipts:
`~/.local/state/conf/zen-vpn-20261206/`.

## d2222 DTail dserver for the laptop (TCP2222)

Every profile adds one wg2 permit, next to the laptop's other lab permits:

```
pass in on wg2 inet proto tcp from 10.99.0.2 to <lab> port 2222 tag gonf_transit keep state
```

Before it, DTail clients on the laptop got "connection refused" on 2222
(this ruleset's `block return`) while SSH on 22 worked, so every client
test needed an `ssh -L` through f0. The r-node and Pi-hole `f3s_guard`
admit the same identity (conf 37863d4); NetBSD pi0/pi1 npf already admitted
2222. Laptop only, lab addresses only, no phone, no NAT. The FreeBSD f-host
PF (`f3s/freebsd-hosts/pf/pf.conf`) admitted the laptop on 22 only; with the
owner's approval it got the same permit (conf ebeb014) the same evening, see
`f3s/freebsd-hosts/pf/README.md`.

Live 2026-11-17, under `live-rollout.lock`: the host guards first (r2, r1,
r0, pi3, pi2, each `f3s-firewall check/apply/confirm` with fresh SSH, lab
trust and dserver banner checks), then trial `d2222-dtail-20261117-a`
re-applied `lab-final` (conf 37863d4; every staged profile equal to the
render, live files equal to the previous render, candidate vs live exactly
`pf.conf`, which `pfctl -o none -nf` accepted on the router). GATE PASS
(new/vpn proofs, router, cluster, DNS, Wi-Fi IPv4/IPv6, DHCP, gateways);
82 loaded pass rules all `(if-bound)`, the one new permit loaded, 12/12
fresh host SSH, laptop 6443 to r0 still closed, and r0/pi2/pi0 answered the
laptop's 2222 dial with an SSH banner. The trial script's own banner check
also probed f0, which timed out at the f-host PF (above), so the script
stopped unconfirmed; the router change itself had passed every check, and
it was confirmed with `j24-gate-checks.py confirm` before the deadline.
Afterwards dgrep/dcat/dmap/dtail ran from the laptop directly against
r0-r2 and pi0-pi3, and after the f-host rollout against all 11 lab dservers. No boot-time input changed, so no reboot canary.
Receipts: `~/.local/state/conf/d2222-dtail-20261117/`.

## c24 lab port (lab-igc1), live since 2026-11-09

`lab-igc1` (`lab.go`) is the live `camera-igc3` profile with the lab moved to
its own port after the human b24 cable move (ISP CPE directly on igc0, lab
switch only on igc1, AP on igc2, cameras on igc3). Differences from
camera-igc3, and nothing else:

- `hostname.igc0` loses `10.20.0.1/24` and the lab ULA; it keeps
  `192.168.1.2`, the retained `192.168.11.2` and `inet6 autoconf -temporary`.
- `hostname.igc1` gains `10.20.0.1/24`, `fd02:ca0b:f1cb:20::1/64` and the
  two local-only policy lines (`inet6 -autoconf`, `inet6 -temporary`) next
  to the retained `10.98.0.1`.
- PF: `lab_if = "igc1"` (anti-spoofing follows), the igc1 DHCP pair of
  rules, one permit `pass in on igc1 inet proto tcp from 10.98.0.0/24 to
  10.98.0.1 port 22` for the host-sourced recovery receipt (the same hosts
  already reach `10.20.0.1:22`), and the profile name in the header, the
  old-management comment (now only the ISP router) and the RA comment. Every other
  rule is camera-igc3's: lab NAT to `192.168.1.2` on igc0, lab ULA
  local-only, Wi-Fi NAT66, Shelly TCP443 pairs, n44 Syncthing, wg2 (its
  `192.168.1.2:51822` endpoint included), recovery for `10.99.0.2` and the
  explicit camera deny.
- dhcpd on igc1 and igc2: the lab subnet with `deny unknown-clients` and the
  four JetKVM MAC reservations, Wi-Fi unchanged.
- `rad.conf` comment and `ACTIVATION.txt`.

Rendering: `ipv6Files` appends the uplink SLAAC line to igc0 when the lab
has its own port (it replaces the policy lines only while the lab shares
igc0), and the RA/rad comments name igc0's real L2 neighbours. post-rack,
post-ap and final changed only their `ACTIVATION.txt` isolation sentence;
every other file of every other profile is byte-identical, and camera-igc3
fully so (plain and canary).

router-rollback: `lab-igc1` is in `profile_ok`, `wiring` (`igc1 igc2
igc3`), `ipv6_profile`, `nat66_profile` and `camera_zone_profile`, not in
`canary_profile` (the canary alias lives on igc0; `bootCanaryStage` and the
trial input refuse it too). `validate_ipv6` expects the policy lines beside
the lab ULA whenever the lab is not on the uplink, and the new
`validate_prefixes` refuses any address of a zone /24 on another zone's
port (the canary on igc0 would be one). Readiness records
`old-management=isp-uplink-only` for lab-igc1 (`old_management`,
`oldManagementReceipt`): after b24 only the CPE shares igc0, so no host can
log in to `192.168.1.2`. Confirmation requires the receipts of
`confirm_roles`: `new`, `recovery` and `vpn` for lab-igc1 (no `old`); the
`new` receipt must come from a lab host in `10.20.0.0/24` and the `recovery`
receipt from one in `10.98.0.0/24` (PF admits both only on igc1, so they
prove the moved port; the laptop's wg2 sessions to those addresses do not),
checked by `proof` and by `validateLabProof` in the trial input. post-rack/post-ap keep `old new
recovery`, every other stage `old new`.

Restore semantics after the cable move: a timed or boot restore returns
camera-igc3, i.e. the lab gateway goes back to igc0, which then faces only
the CPE. The lab keeps its L2 traffic, recovery `10.98.0.1` stays on igc1
and wg2 terminates on the router, so management survives, but the lab has
no gateway (internet, DNS via the router, wg0 public peers, Wi-Fi Shelly
pairs) until a fixed retry or the user's separate reverse cable action. The
cutover packet (IQ
`topics/infra/f3s/network/router/history/cutover-b24-c24.md`) holds the
sequence, the proofs and the fallback.

Fixtures in `checks/rollback.ksh` loop over every rendered profile
directory (since g74 exactly the four kept profiles) for `profile_ok`, `wiring` and
`validate`, instead of a hand-written list. The c24 cases cover the
refusals (gateway on both ports, address/macro mismatch, ULA on the uplink,
igc0 canary and other zone addresses on a second port, missing or misplaced
policy and SLAAC lines, recovery moved, DHCP binding, camera deny and
permit, rad on igc1, pre-b24 readiness value), activation order (drain from
igc0 before adding to igc1, recovery never deleted, policy and SLAAC calls,
dhcpd igc1 igc2, NAT66 and rad), SLAAC on igc1 refusing acceptance, no boot
canary, the lab-host `new` and `recovery` receipts (the laptop's refused),
the required recovery and VPN receipts, and timed, boot and confirmed
paths. The rendered `ACTIVATION.txt` allows staging at any time and forbids
activation before the user's b24 confirmation. Nine controller mutants
(one per new check) each fail the suite.

Live 2026-11-09 18:41 UTC after the user's b24 cable move (IQ
`CUTOVER-B24-C24.md`, outcome table). **Defect found in review (B1): dhcpd
did not serve igc1.** OpenBSD dhcpd (`dispatch.c` `discover_interfaces`)
matches a subnet only against an interface's first IPv4 address and drops
the interface otherwise, reporting it only on stderr before daemonizing.
After a live activation igc1 lists the retained `10.98.0.1` before
`10.20.0.1` (a boot would follow `hostname.igc1` and list `10.20.0.1`
first), and `dhcpd.conf` had no `10.98.0.0/24` subnet, so dhcpd held one bpf
device (igc2) and only rcctl's flags said `igc1 igc2`. The JetKVMs kept
their old ISP leases and stayed reachable lab-to-lab via the retained
`192.168.1.x` aliases. Fix:

- `labDHCPNetwork` (profiles.go) puts the lab subnet and a pool-less
  recovery subnet in one `shared-network igc1-lab` with
  `server-identifier 10.20.0.1` (PF admits DHCP on igc1 only to
  255.255.255.255 and 10.20.0.1), for every stage with the lab and the
  recovery address on igc1 (lab-igc1, post-rack, post-ap; `final` has no
  recovery address and keeps the plain subnet). No other file changes.
- router-rollback `validate_dhcp_networks` refuses a candidate whose
  `dhcpd.conf` lacks a subnet for any IPv4 /24 of a served port, or puts
  several of them outside one shared-network; `confirm` refuses unless
  `dhcpd_listening` sees one bpf device per flagged port.
- Fixtures: both broken `dhcpd.conf` shapes refuse at stage; confirm
  refuses with a dropped port or no dhcpd. Mock `fstat` and `pgrep -x dhcpd`.
  Four more mutants (no network validation, no listen check, no grouping
  check, the old render) each fail the suite.
- `checks/dhcp-probe.py`: raw DHCPDISCOVER/REQUEST probe (stdlib, Linux,
  root, broadcast flag, never changes the host's addresses) for real
  DISCOVER-to-OFFER proofs from a lab host (r0) and the laptop's Wi-Fi.

## h24: lab-igc1 reapply, reboot and boot fallback (2026-11-09)

`lab-igc1` has no boot canary (its fixed alias lives on igc0, which
`validate_prefixes` refuses), so h24 tested its boot fallback with an
**identical** trial instead: stage (candidate == live == HEAD render, 10
files), readiness, arm (window 1200), activate, GATE PASS, then the guards
of `reboot_canary` (active-unconfirmed, more than 300 s left, cron, no
queued or running upgrade, the three proofs, live files unchanged) and a
plain `doas shutdown -r now` while unconfirmed. The router was back in 40 s
with `status=restored-at-boot profile=lab-igc1` and no pending rollback:
the early-boot hook restored the snapshot. Because snapshot and candidate
were the same lab-igc1 files, either outcome of the restore booted
lab-igc1. All persistent files, `/etc/rc` and `sysctl.conf` were unchanged.
After boot igc1 lists `10.20.0.1` first (live activations list `10.98.0.1`
first); dhcpd held both bpf devices and offered a reserved JetKVM address on
igc1 in both orders. A second identical trial was confirmed (reapply
persistence). There is still no gonf task that reboots a non-canary
profile; the reboot was the operator's own command.

DHCP authority: OpenBSD dhcpd is authoritative by default and NAKs an
INIT-REBOOT request for a foreign address on igc1 (probe from r0: `DHCPNAK
on 192.168.1.250`). The JetKVMs' ISP leases are in REBINDING (ciaddr set,
no requested-address option), which OpenBSD dhcpd ignores whatever the
setting, so `authoritative;` is not rendered (comment in `labDHCPNetwork`).
Private receipts: `~/.local/state/conf/h24-20261109/`; acceptance record in
IQ `topics/infra/f3s/network/router/history/next-session.md`
(h24 section).

## j24: temporary router and recovery settings retired (2026-11-11)

Order: router leftovers without clients first, then the hosts' recovery
path, and the router's igc1 recovery subnet last.

- **Step A (live, confirmed):** inventory `RouterProfiles{}` no longer
  retains `192.168.11.2`, the f0 -> AP `10.30.0.2` TCP22 migration flow or the
  shared-wire JetKVM canary; `lab-igc1` renders no SSH/ICMP from
  `192.168.1.0/24` to `192.168.1.2` (`oldManagementRules`; earlier stages are
  byte-identical). Trial `j24-a-lab-igc1-20261111-a`: stage (every staged
  profile equal to the render, candidate vs live exactly `hostname.igc0` and
  `pf.conf`), readiness, arm, activate, GATE PASS (new/recovery/vpn plus the
  c24 gate checks), igc0 IPv4 only `192.168.1.2`, f0 -> AP refused, AP SSH
  still on-link from Wi-Fi, confirm. A 60 s igc0 capture before saw no
  `192.168.11.0/24` client. The rollback fixture passed on the router.
- **Hosts:** the migration helpers gained `retire-recovery` (see the f-host,
  Rocky and NetBSD helper READMEs/sources); all hosts (f3 and its stopped
  freebsd guest included, see below) answer the laptop through the
  `10.20.0.1` default, without a `10.98.0.x` address. The r-node and Pi-hole nft guards dropped their
  recovery entries.
- **f3** (user decision 2026-11-11) got the same retire-recovery. Its stopped
  freebsd guest followed later that day (task 374): retire, retire-recovery,
  a clean reboot on `10.20.0.139` only with default `10.20.0.1`, then it was
  stopped again.
- **Step C, live:** profile `lab-final` (`lab.go`) is `lab-igc1` without
  `10.98.0.1`, the wg2 and igc1 recovery permits, the `10.98.0.0/24`
  anti-spoofing line and the recovery DHCP subnet. router-rollback: listed in
  `profile_ok`, `wiring`, the IPv6/NAT66/camera lists and `lab_port_profile`
  (isp-uplink-only readiness, lab-host `new` receipt); `confirm_roles` is
  `new vpn`; `validate` refuses any `10.98.` leftover in it and still requires
  the recovery address in every other profile; activation keeps `10.98.0.1`
  across the drain only if the candidate does; `ready` skips the
  current-cabling recovery check for it (as before for shared-igc0) and
  lab-final refuses a recovery receipt. Fixtures cover refusals,
  activation, receipts, timed restore to lab-igc1, confirmation, lab-igc1
  refusing to arm without live recovery and a boot restore; a mutant that
  always keeps `10.98.0.1` fails them.
  Trial `j24-c-lab-final-20261111-a` confirmed 12:56:24Z (GATE PASS new/vpn,
  12/12 fresh host SSH, no 10.98 on the router). Reboot test: identical
  unconfirmed trial `...-boot`, `shutdown -r` 12:57:38Z, back in 40 s with
  `restored-at-boot profile=lab-final`; confirmed identical reapply
  `...-final` 13:01:06Z (the first gate run failed only the laptop's Wi-Fi
  DHCP probe, which missed an OFFER dhcpd logged; the rerun passed).
- **k34 retired** (its code and RECOVERY-TUNNEL.md were deleted in task 674;
  see git history): router side, gateway key line and the
  controller key material; the router keeps no recovery path besides wg2.

## l24: camera-zone hardening before the cameras (2026-11-11)

Two review notes on the camera zone, done before m24 cables igc3. Recorder
access and camera update permits are not part of this step: they wait for
the recorder identity, camera details and update policy (IQ
`topics/infra/f3s/network/router.md`, task l24).

- **If-bound states in lab-final** (g24 review N2). PF looks a packet up in
  the state table before it evaluates any rule. With floating states a device
  on igc3 could send packets matching a state created on another port (the
  replies to the router's own DNS and NTP queries on igc0, a lab flow), and
  the quick camera deny would never see them. `lab-final` (`ifBoundStage`,
  `ifBoundStates` in `camera.go`) now gives every `pass` rule
  `keep state (if-bound)`: a state only matches packets on the interface it
  was created on. Every routed flow already passes on both sides (the
  `gonf_transit` tag), so nothing needs a floating state. The global
  `set state-policy floating` stays: the arm snapshot restores it plus
  `pfctl -sr`, which carries the per-rule option. Older profiles keep their
  accepted bytes. router-rollback refuses an `ifbound_profile` candidate
  with any stateful expanded `pass` (PF's default keep state included) that
  lacks `(if-bound)`; quoted text such as a label cannot fake it.
- **camera_deny_first** reads only the rule header (`pass [in|out]
  [log [(...)]] [quick] on IF`) after removing quoted strings, so a label
  like `"x on igc0 y"` no longer makes an interface-less permit look
  concrete. `anchor` and `load anchor` lines refuse anywhere in the file or
  its expansion: rules loaded into an anchor at runtime could permit the
  port, and the helper does not own their loaders.
- **Zone detection** (`camera_rules`) reads the table declarations from the
  expansion. A pass or translation rule names the zone when it carries a
  `10.40.` address, a prefix or range overlapping `10.40.0.0/24`
  (`10.0.0.0/8`), a negation that admits the zone (`! 10.20.0.0/24`, or
  `! <t>` unless `<t>` is const and covers the whole zone without a negated
  entry inside), or a table that overlaps the zone or whose contents are not
  fixed by the file (not const, loaded from a file, or a non-address entry,
  so `<recorders>` and `<camera_updates>` stay covered). IPv6 rules get only
  the port check. `any` is not treated as naming the zone: the deny-first
  check, not the address check, keeps unrestricted permits off the port.
  pfctl prints tag names unquoted (after the state options), so quoted
  multi-word tag names refuse (`tag`, `tagged`, `!tagged`, either quote) and
  the if-bound check ignores the text from the tag on.

A later recorder or update permit has to be a quick, if-bound rule on each
side (in on its source port with the transit tag, `pass out quick on
$cam_if ...` before the deny), and validate_camera has to admit exactly that
reviewed shape; today it still refuses any permit into the zone.

Fixtures in `checks/rollback.ksh` cover each new refusal with real
`pfctl -o none -nvf` on the router (labels and tags before the deny, `log
(...)` options, anchors before the deny and inline, a /8 supernet, a range,
an admitting negated prefix and table, a supernet table, a mutable table, a
negated table with a hole, a supernet NAT, multi-word tags; lab-final rules without
`(if-bound)`, with the default state, with a faked label and with
`(floating)`) and controls that must still pass (quoted zone text, negations
that exclude the zone, neighbouring prefixes and ranges, `no state` and
combined state options, `log (...)` options and a quoted one-word tag).
The previous helper fails the new label, tag, anchor, supernet, range,
negation, table and NAT fixtures. The harness's `pfctl -f` mock recognises
lab-final's CPE router-advertisement permit with its if-bound state.


Live 2026-11-11 under `live-rollout.lock`: trial `l24-ifbound-20261111-a`
(conf da0e470; every staged profile equal to the render, helper equal to
HEAD, live files equal to the previous lab-final render, candidate vs live
exactly `pf.conf`) passed the gate (fresh new receipt via pi0, VPN receipt,
router/cluster/DNS/Wi-Fi IPv4+IPv6/DHCP on igc1 and igc2/lab gateways) and
the l24 checks (81 loaded pass rules all `(if-bound)`, no state bound to
`all` after the activation flush, the VPN SSH state on wg2, 12/12 fresh
host SSH) and was confirmed at 14:16:31Z. A router ping to 10.40.0.11 still
hits the camera deny. No reboot test: only `pf.conf` changed, which boot
loads with the same `pfctl -f` the activation used. Receipts:
`~/.local/state/conf/l24-20261111/`.

## rs4: unbound includes local names (live since 2026-12-03)

Every profile's `unbound.conf` now ends with
`include: "/var/unbound/etc/local.d/*.conf"` (`profileDNS`). The directory
belongs to the normal task `triggerfish_local_names` (`localnames.go`),
not to this helper: it holds A/AAAA and PTR records for the lab view's
names (`etchosts.UnboundLocalData`; the names whose lab address differs from
the public zone, the router's own, are left out), the extra names whose
values are gonf secrets (etchosts `aux.go`) among them, validated against
the live `unbound.conf` before they are installed. The helper neither
snapshots nor restores the directory, and a glob that matches nothing is
valid, so restoring an older profile keeps unbound working. The task
restarts unbound on a change only while the live profile carries the
include line.

Live 2026-12-03, under `live-rollout.lock`: the fragment was installed
first (inert), then trial `rs4-unbound-20261203-a` re-applied `lab-final`
(gonf built from conf 0efa7d9; every staged profile equal to the render,
live files equal to the previous render of 8c55d46, candidate vs live
exactly `unbound.conf`). The first gate failed only `dhcp_igc2` (the
laptop's Wi-Fi DHCP probe got no reply; it had also failed once in a
read-only check run before arming and passed on the two runs after). The
full gate, re-run inside the window, passed; so did the step checks: 82
loaded pass rules all `(if-bound)`, no floating state, the VPN SSH state on
wg2, 12/12 fresh host SSH, unbound running with the include, the lab-view
names forward and reverse on 10.20.0.1 (from pi2) and 10.30.0.1 (from the
laptop), and `triggerfish.lan.buetow.org` still answering its public
192.168.1.2. Confirmed at 07:20:01Z. No boot-time input changed besides
`unbound.conf`, which boot starts with the same `rc_pre` check, so there was
no reboot test. Receipts: `~/.local/state/conf/rs4-20261203/`.

## ss4: aux forward in lab-final (2026-12-03)

`lab-final` can carry an aux forward (`aux.go`): one lab address that the
other networks reach on a fixed set of TCP and UDP ports. Its addresses and
ports are the git-ignored gonf secret `triggerfish/aux/forward`
(`paths.TriggerfishSecret`, line format in `ParseAuxForward`), which
`triggerfish_profiles_candidates` reads with `MustSecret`: a controller
without it fails the recording instead of staging a lab-final that drops the
forward. No value is in this repository; `etchosts/check-offline.py` fails if
one reaches a tracked file. The other three profiles render byte-identical.

- **Routed:** Wi-Fi (`<wifi>` on `$wifi_if`) and the wg2 laptop `10.99.0.2`
  reach the lab address on the listed ports.
- **Local:** an optional host address per segment (`uplink` igc0 in
  `192.168.1.0/24`, `wifi`, `camera`), a `/32` alias in that port's
  `hostname.if` after its `/24` line, forwards the listed ports with
  `rdr-to` to the lab address, only for sources of that segment. Every other
  port of such an address hits `block return log all`; no router service
  answers on it. The parser refuses an address outside its segment, a
  gateway, the CPE, the AP, the Shellys, `<outdoor>` and the Wi-Fi and CPE
  DHCP pools.
- Every rule is `pass in log quick ... tag gonf_transit` (if-bound, as all of
  lab-final), after anti-spoofing and before the camera deny. `quick` keeps
  the later wg2 lab permits from taking the match and its log. The existing
  tagged egress permit forwards the packets; there is no source translation:
  replies return through the lab host's default route, the router, which
  reverses the `rdr-to` on the arriving segment's state.

router-rollback:

- `validate_hostnames` admits `inet alias A 255.255.255.255` only for a host
  (`.1`–`.254`) of a `/24` the same file carries, never one of that file's
  `/24` addresses (`host_aliases_inside`). Such an alias adds no connected
  route and follows the gateway, so the gateway stays the port's first IPv4
  address (dhcpd's binding, c24 B1); `validate_dhcp_networks` skips it.
- `validate_camera` admits exactly one permit shape into the camera port:
  the text `pass in log quick on $cam_if inet proto tcp|udp from
  10.40.0.0/24 to A port P|{ P ... } rdr-to T tag gonf_transit keep state
  (if-bound)` (`AUX_TEXT`), and in pfctl's expansion (`aux()` in
  `CAMERA_AWK`) the same rule per port, with `A` a `/32` alias of the camera
  port's hostname file and `T` a lab host. `camera_rules` and
  `camera_deny_first` exempt only that shape; any other source, destination,
  target, a rule without `log` or `quick`, outbound, floating, or naming the
  zone from another port still refuses. Replies leave the camera port through
  the inbound state; the quick denies stay.

Fixtures (`checks/rollback.ksh`, example addresses and ports only): the
accepted shape on all three segments, refusals for a host alias outside its
port's `/24`, on a broadcast address or with another netmask, eight camera
variants and a forward to a camera alias from Wi-Fi, and an activation that
adds the aliases after each gateway, then a timed restore that removes them.
The HEAD helper fails the accepted case (`camera zone must stay
default-deny`).

Live 2026-12-03, under `live-rollout.lock`: the target host's guard first
(secret rules, applied and confirmed with `f3s-firewall`), then trial
`ss4-aux-20261203-a`
re-applied `lab-final` (gonf built from conf abc79fa; every staged profile
equal to the render, the helper equal to that commit, live files equal to
the previous render, candidate vs live exactly `hostname.igc0`,
`hostname.igc2`, `hostname.igc3` and `pf.conf`; window 900 s). The first
gate failed only `dhcp_igc2` (the laptop's Wi-Fi DHCP probe, as in rs4); the
second passed. Step checks passed: every loaded pass rule `(if-bound)`,
no floating state, 12/12 fresh host SSH, unbound names, each port's gateway
still its first IPv4 address, the `rdr-to` rules and the camera deny
loaded. From the laptop, the forwarded ports behaved as expected over the
Wi-Fi host alias, routed over Wi-Fi and over wg2; the target host recorded
the client source, and pflog's rule number told the `rdr-to` path from the
routed one. Other ports of the Wi-Fi alias, the other segments' aliases from
Wi-Fi and the target's other ports were refused. The first routed-Wi-Fi
test connection failed on the laptop (no SYN reached the router per pflog);
its retry passed and the trial was confirmed at 07:48:20Z. Not tested end to end: the
uplink and camera aliases (no client on igc0 besides the CPE, igc3 has no
carrier). No reboot test: the boot-time change is three standard
`inet alias A 255.255.255.255` lines, which netstart applies after each
gateway line. Receipts: `~/.local/state/conf/ss4-20261203/`.

## us4: tighter aux checks (2026-12-04)

`validate` now refuses aux shapes that `aux.go` never renders but the ss4
checks admitted:

- `validate_host_aliases`: no `/32` host alias on the lab port (the lab has
  no local aux address; lab hosts reach the target directly), and none on an
  address of pf.conf's `<outdoor>` table (`outdoor_aliases`), which is a
  camera's.
- `aux_one_target` (in `validate_camera`, over pfctl's expansion): every
  `rdr-to` names one single address, a lab host (`10.20.0.2`–`.254`). The
  only `rdr-to` rules of the profiles are the aux forward's, and every
  segment's local address forwards to the same target. `aux()` checks each
  camera rule on its own; this ties them to the other segments' rules and
  checks those rules' target too. A pool, list or table refuses.

Fixtures (`checks/rollback.ksh`, example addresses and ports only): the aux
cases now start from a lab-final without the rendered forward (`aux_strip`),
so the suite also runs on a render with the gonf secret; the accepted shape
gained the routed Wi-Fi rule. New refusals, through `validate` alone: two
segments forwarding to different lab hosts, a camera rule with another
target than the rest, a target outside the lab on igc0, a `/32` on the lab
port, and an `<outdoor>` address as an alias with and without a camera
forward to it. The HEAD helper accepted all six.

The helper reaches the router with the next guarded trial's
`triggerfish_rollback_setup` (Operational); this change was not deployed on
its own. The fixture suite ran on the router (disposable root, mocked mutations)
with the render with and without the secret; the unmodified secret render of
`lab-final` passes the new `validate`, and its files equal the live ones.

## 4t4: wg2 laptop to the frontends' web ports through home (2026-12-04, reverted)

**Reverted the same day (user decision).** wg2's endpoint `192.168.1.2` is
reachable only at home, and at home the laptop's Wi-Fi traffic already
leaves from the home address the Gogios page admits, so the wg2 path added
nothing. Away from home (no wg2 handshake, wg0 down) it dropped TCP 80/443
to the frontends. Gogios access stays: home over Wi-Fi, away over wg0. The
two rules and `wg2web.go` are gone; every profile renders byte-identical to
the render before 20a4cbd (sha256 of all files compared). The behaviour-neutral split of
`profilePFWithIPv6` stays. The laptop's generated `wg2.conf` was reverted
first (generator ec7d062: only TCP 80/443 to the frontends had used wg2;
now both frontends route via Wi-Fi again and no table 51822 rule is left).
Revert trial `4t4-revert-20261204-b` (conf 0943871, window 900 s): the
fixture suite passed on the router with both renders, candidate vs live
exactly `pf.conf`, GATE PASS, step checks passed (112 pass rules, all
`(if-bound)`, 12/12 fresh host SSH), aux state unchanged, no loaded rule
names the frontends and none NATs `10.99.0.2`; confirmed at 10:01:57Z.
Afterwards every live network file equals the render and a pflog capture
while curling the frontends showed no wg2 line. What follows is the
original record.

`lab-final` (only; `wg2web.go`) let the wg2 laptop reach the two public
frontends on TCP 80 and 443, so the requests arrive from the home's public
IPv4 (the Gogios page admits wg0 and that address, task or4):

```
match out on igc0 inet proto tcp from 10.99.0.2 to { 23.88.35.144, 46.23.94.99 } port { 80, 443 } nat-to 192.168.1.2
pass in log on wg2 inet proto tcp from 10.99.0.2 to { 23.88.35.144, 46.23.94.99 } port { 80, 443 } tag gonf_transit keep state (if-bound)
```

The addresses come from the frontends inventory (`frontends.MustServer`).
The match rule follows the lab/Wi-Fi translation, which covers only their
own prefixes; the permit follows the laptop's other wg2 permits and, like
them, is not quick (nothing later matches a public destination from wg2).
The shared tagged egress permit forwards it. IPv4 only: wg2 has no IPv6.
Everything else from wg2 to a public address still hits `block return log
all`. The laptop side, which flows enter wg2 at all, is wireguardmeshgenerator's
`access_networks.wg2` (`policy_routes`: only TCP 80/443 to those two
addresses use wg2; SSH on port 2 and wg0's UDP keep the normal uplink).
`profilePFWithIPv6` was split into `pfHeader`, `pfAntiSpoofing`,
`pfSharedPermits` and `pfStagePermits`; every other profile renders
byte-identical.

Live 2026-12-04, with the live lock held: the fixture suite passed on the
router with the render with and without the aux secret, then trial
`4t4-wg2web-20261204-a` re-applied `lab-final` (gonf built from conf 20a4cbd;
every staged profile equal to the render, live files equal to the previous
render, candidate vs live exactly `pf.conf`; window 900 s). GATE PASS on the
first run, step checks passed (116 loaded pass rules all `(if-bound)`, no
floating state, 12/12 fresh host SSH, unbound names, aux router state
unchanged). With the laptop's generated `wg2.conf` installed: TCP 80/443 to
both frontends routed via wg2 from `10.99.0.2`, their port 2, UDP 56709,
TCP 2443, plain lookups and IPv6 via Wi-Fi; pflog logged `pass in on wg2` by
the four new rules, and a port-2 dial forced into wg2 was refused by the
default block; both frontends logged the requests from the same public
address as a Wi-Fi control request. The first web check failed only in its
own frontend-log parser and put the laptop back; the fixed rerun passed and
the trial was confirmed at 09:46:10Z. No reboot test: only `pf.conf`
changed. Receipts: `~/.local/state/conf/4t4-20261204/`.

## OpenPaper frames: Wi-Fi TCP/80 to pi0 and pi1 (lab-final only)

The two wall-mounted OpenPaper L frames sit on home Wi-Fi and fetch one
JPEG per wake from bozohttpd on pi0 and pi1. Wi-Fi has no lab permit, so
lab-final gains one logged rule. It is rendered by `openPaperFrameRules`
from `pfStagePermits`, not by `shellyControllerRules`, because that block
is copied into every profile and its comment line must stay. `ifBoundStates`
adds `(if-bound)`. The rendered rule is:

```
pass in log on $wifi_if inet proto tcp from { 10.30.0.30, 10.30.0.31 } to { 10.20.0.125, 10.20.0.126 } port 80 tag gonf_transit keep state (if-bound)
```

`10.30.0.30` and `10.30.0.31` are outside the DHCP pool and outside `.1`,
`.2`, `.28`, `.29` and the aux alias `.87`. On 2026-12-12 neither was in
`dhcpd.leases` or the igc2 ARP table, and neither answered a ping from
triggerfish. The frames had not joined Wi-Fi, so there is no MAC to put in
a host statement: `openPaperReservations` returns nothing and every
`dhcpd.conf` stays byte-identical. The CGI allowlist on the Pis is the same
pair (`gonf/openpaper`). `wifi-ipv6-nat66`, `camera-igc3` and `lab-igc1` do
not gain the rule. `checks/rollback.ksh` greps the if-bound line in
`lab-final` and asserts the address is absent from those older profiles and
from `lab-final`'s `dhcpd.conf`.

`pass out inet tagged gonf_transit` forwards the packet. The only NAT is
`match out on igc0`, so the Pi sees the frame's `10.30` address. pi0/pi1
npf already accepts TCP/80 on `mue0`. The permit is port 80 to those two
hosts only. It does not open SSH or any other lab host. It does reach the
rest of bozohttpd, including `/cgi-bin/f3sctl`; that CGI checks its key
before it routes. Do not point an f3sctl client at `http://10.20.0.125` or
`.126`.

Live trial `openpaper-20261212-b`, window 900s, confirmed 2026-12-12T14:32:25Z.
Candidates differed only in `lab-final/pf.conf` and `lab-final/ACTIVATION.txt`
(stage digest `79dee0a531e24ee377a9af485ae01e8d1a4b312f3a8a5bc69d99d69669ae1a8f`);
`dhcpd.conf` did not change. Proof `new` was `10.20.0.125 55362 10.20.0.1 22`
and proof `vpn` was `10.99.0.2 60764 10.99.0.1 22`. With wg2 down and `/32`
routes for the probed lab hosts pinned via `10.30.0.1` on the Wi-Fi NIC,
`10.30.0.30` and `.31` each received a baseline JPEG from both Pis, and a
second fetch from `.30` to pi0 returned a different ETag. From `.30`, TCP
22/443/2222 on pi0 and TCP/80 on `10.20.0.151` were refused, and the real
Wi-Fi address `10.30.0.110` was refused on pi0 port 80. `dhcpd` and `unbound`
were up after wg2 returned. An earlier token `openpaper-20261212-a` was
activated and then restored: the laptop's ethernet default route had stolen
`10.20.0.0/24` once wg2 was stopped, so that run's Wi-Fi check never reached
the new rule. Activate still drops the SSH session that delivers it
(`pfctl -f`); the trial is confirmed only after a fresh status read says
`confirmed`.

## Indoor camera on igc3: DHCP reservation, NTP and web UI (lab-final only, 2026-12-15)

The first camera on the camera port is the indoor Reolink FE-P fisheye
(MAC `ec:71:db:37:aa:75`, read from its DHCP discovers on igc3), powered by
a PoE injector. By user decision it keeps DHCP on, and the router gives it a
fixed address, so the address is set in gonf and not in the camera's
settings. Only `lab-final` changes (`camera.go`: `indoorCamera`,
`indoorCameraRules`, `indoorCameraDHCP`). `wifi-ipv6-nat66`, `camera-igc3`
and `lab-igc1` keep their bytes:

- `dhcpd.conf` declares `10.40.0.0/24` with `option routers` and
  `option ntp-servers 10.40.0.1`, `deny unknown-clients` and no pool, plus
  `host incam0 { hardware ethernet ec:71:db:37:aa:75; fixed-address 10.40.0.15; }`.
  `services.conf` binds dhcpd to `igc1 igc2 igc3`. Before igc3's /32 aux alias,
  igc3's first address is `10.40.0.1`, so dhcpd binds it.
- `ntpd.conf` also listens on `10.40.0.1`.
- `pf.conf` adds these lines between the g24 header comment and the quick
  camera deny:

```
pass in log quick on $cam_if inet proto udp from any port 68 to { 255.255.255.255, 10.40.0.1 } port 67 keep state (if-bound)
pass out log quick on $cam_if inet proto udp from 10.40.0.1 port 67 to any port 68 keep state (if-bound)
pass in log quick on $cam_if inet proto udp from 10.40.0.15 to 10.40.0.1 port 123 keep state (if-bound)
pass out log quick on $cam_if inet proto tcp from { 10.99.0.2, 10.99.0.4 } to 10.40.0.15 port { 80, 443, 9000 } tagged gonf_transit keep state (if-bound)
pass in log on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to 10.40.0.15 port { 80, 443, 9000 } tag gonf_transit keep state (if-bound)
```

Port 9000 is Reolink's own Baichuan protocol. Current Reolink firmware
ships with HTTP, HTTPS, RTSP and ONVIF disabled; only 9000 answers. The
first setup (enabling HTTPS and RTSP, the admin password) therefore goes
over 9000, for example with `reolink_aio` from the laptop.

The camera's own settings are gonf too: `camera_incam0_config` (package
`gonf/camera`, run on earth or zen) declares the ports (HTTPS and RTSP
only), NTP `10.40.0.1`, Europe/Sofia with EU summer time, the name
`incam0`, SD card recording on motion/person/vehicle events and the guest
user `motioneye`. It compares over the HTTPS API and sets only what
drifted. After a factory reset the camera needs the 9000 setup again first
(admin password `Infra/incam0-admin`, HTTPS on), then this task.

The camera gets no internet, DNS, NAT or RTSP access. The only flows it can
start are DHCP and NTP with the router. The recorder permit (TCP 554) waits
for the recorder decision (IQ
`topics/infra/f3s/network/router/deployment.md`, l24). The
laptops reach the web UI through a `10.40.0.15/32` route that
wireguardmeshgenerator adds to earth's and zen's wg2 configs; the router's
`hostname.wg2` does not change.

Helper (`router-rollback`): until now `validate_camera` refused every
permit into the zone except the aux forward. `cam()` now admits exactly the
expanded shapes above for one camera host 10.40.0.2–254 that is no /32 host
alias of the port. It requires a dedicated camera port, logging and if-bound
states, `quick` on the camera port, and the transit tag on both sides of the
web flow. `CAM_TEXT` admits the matching file text. `camera_rules` and
`camera_deny_first` exempt `cam()` like `aux()`. `validate_camera_dhcp`
refuses a pool or a missing `deny unknown-clients` in the camera subnet, and
any `fixed-address` in the zone on the gateway, the broadcast address or an
aux alias. `lab-final` must bind dhcpd to `igc1 igc2 igc3`, and
`persist_candidate` sets those rc flags.

Fixtures (`checks/rollback.ksh`) assert the rendered lines, the
reservation, the binding and the ntpd listener in `lab-final`, and their
absence from the older profiles. They also refuse a wider NTP source,
another router port or protocol, a missing `log` or `quick`, NTP to a lab
host, web on port 80, an untagged or any-source web permit, a wg2 permit to
the whole zone or from the phone, the camera host on `.1` or `.255`, DHCP to
`any` or to port 69, and DHCP from any source port 67. On the DHCP side they
refuse a `lab-final` binding without igc3, a pool, a subnet without
`deny unknown-clients`, and a reservation on `.1` or on the aux alias. Two
controls: the same permits for an outdoor address validate, and a web
permit for earth alone refuses, because the reviewed text shape is the
laptop pair. The j24 activation fixture expects
`rcctl set dhcpd flags igc1 igc2 igc3`. `cam()` admits the web ports 80,
443 and 9000, and nothing else.

Live 2026-12-15, two guarded `lab-final` reapplies (window 900 s each).
Each ran with the fixture suite green on the router, the helper equal to
HEAD, every staged profile equal to the render, and the live files equal
to the previous render:

- `indoorcam-20261215-a` (conf 9b15799, port 443 only): candidate vs live
  `dhcpd.conf`, `ntpd.conf`, `pf.conf`. Gate PASS, all hosts fresh SSH,
  dhcpd on `igc1 igc2 igc3`, ntpd on `10.40.0.1.123`. dhcpd logged
  `DHCPACK on 10.40.0.15 to ec:71:db:37:aa:75 via igc3`. The web check
  failed: tcpdump on igc3 showed the SYN forwarded and a RST from the
  camera's own MAC, so the camera had 443 closed. The router path was
  proven, so the trial was confirmed by hand at 19:27:56Z.
- `indoorcam-20261215-b` (conf e7a05ec, ports 80/443/9000): candidate vs
  live only `pf.conf`. Gate PASS. Earth opened TCP 9000 on the camera,
  which had re-leased `.15` after a power cycle (19:34:27Z). The script's
  ARP check fired before any traffic had made the router resolve the
  camera; a manual `arp -n` then showed the entry. Confirmed 19:39:56Z.
  `reolink_aio` 0.21.16 over 9000 then enabled HTTPS and RTSP on the
  camera, and `https://10.40.0.15/` answers 200 from earth over wg2. The
  camera is named `incam0` (etchosts; first `indoorcam`, renamed the
  same day).

Receipts: `~/.local/state/conf/indoorcam-20261215/`.

### Recorder permit: pi2 reads RTSP (trial c)

motionEye runs in Docker on pi2 (`10.20.0.127`, gonf `motioneye`) and
reads the camera's RTSP sub-stream. `lab-final` adds, before the quick
camera deny (`camera.go`: `cameraRecorder`):

```
pass out log quick on $cam_if inet proto tcp from 10.20.0.127 to 10.40.0.15 port 554 tagged gonf_transit keep state (if-bound)
pass in log on $lab_if inet proto tcp from 10.20.0.127 to 10.40.0.15 port 554 tag gonf_transit keep state (if-bound)
```

The address is a literal, not the `<recorders>` table: the helper reads a
mutable table as naming the whole zone. `cam()` admits these two expanded
shapes for one lab host `.2`-`.254` and port 554 only (inbound on igc1 with
the tag, outbound on the camera port carrying it); the text check admits
the `$cam_if` line only with a single lab address. The fixture refuses the
whole lab, another port, an untagged permit, the router `.1` as source and
the whole camera zone as destination. The DHCP host declaration was
renamed `incam0` in the same trial.

Live 2026-12-15, `indoorcam-20261215-c` (conf 3bc7ad0, window 900 s): the
fixture suite green on the router, read-only pre-checks PASS, candidate vs
live only `dhcpd.conf` and `pf.conf`. Before it pi2's connect to the camera
on 554 got the router's RST. Gate PASS. The step checks passed for every
point of the change: pi2 opened TCP 554 on `10.40.0.15`, both recorder rules
loaded, `host incam0` live, earth's 9000 connect, the camera's ARP entry,
dhcpd and ntpd, every host's fresh SSH. Only r2's routed ping failed; its SSH
banner answered, pi3 on the lab pings r2, and r2 failed the same ping in
trial b, so r2's own firewall drops ICMP from wg2. Confirmed by hand at
20:05:10Z.

## b35: confirm refuses a client zone that passes no frames

Incident 2026-12-15: a `lab-final` reapply (conf 3bc7ad0) was confirmed
at 22:05 EET while igc2 had stopped passing frames. The port still said
`status: active`, but Ipkts/Opkts were frozen, tcpdump on igc2 was silent
and no Wi-Fi client resolved. Wi-Fi was down from about 22:04 to 22:39,
when an AP reboot bounced the link (IQ
`topics/infra/f3s/network/wifi-troubleshooting.md`, "Incident
2026-12-15"). The SSH receipts and the controller's service checks never
cross the Wi-Fi or camera zone, so nothing caught it.

`confirm` now runs `zones_live` as its last check, after the receipts,
`services-checked` and `dhcpd_listening`:

- It reads Ipkts from the `<Link>` row of `netstat -n -I PORT` for the
  Wi-Fi port (igc2 in every profile) and waits `ZONE_WINDOW` (5) seconds
  under the journal lock. It then reads Ipkts again. The Wi-Fi zone must
  have received frames. A frozen or unreadable counter refuses with
  `Wi-Fi zone igc2 received no frames in 5s; not confirming`. ARP is no
  evidence here: the router rarely talks to the AP (10.30.0.2) over IPv4,
  so it is often missing from `arp -an` even while Wi-Fi works, and an
  entry stays up to 20 minutes after the link dies. On 2026-12-16 igc2
  received 60-150 frames a second (two daytime samples; AP and client
  broadcast/multicast keep it above zero even when idle).
- The camera zone is sampled in the same window, but only on a dedicated
  camera port whose candidate `dhcpd.conf` reserves a camera host. Today
  that is only `lab-final` (incam0, `10.40.0.15` on igc3).
  `wifi-ipv6-nat66` keeps the zone on the shared igc0, and `camera-igc3`
  and `lab-igc1` render it with no client, so the camera zone is skipped
  for them. A camera can be idle for a window, so either rising Ipkts on
  igc3 or a resolved, unexpired ARP entry for the reservation on igc3
  passes. Activation flushes the port's routes and deletes its addresses,
  which drops the old entries, so a live entry was resolved after
  activation. Otherwise it refuses with `camera zone igc3 received no
  frames in 5s and 10.40.0.15 has no live ARP entry; not confirming`.

A refusal leaves the trial `active-unconfirmed`, and the deadline tick
restores it. While confirm holds the lock, the NAT66 egress helper skips
that minute, as it does for any other rollback operation.

Fixtures (`checks/rollback.ksh`): the `netstat -n -I` mock adds 7 to a
port's Ipkts on each read. `frozen.PORT` holds the count, `no-counter.PORT`
drops the row, and `arp` lists `$BASE/arp`. With `ZONE_WINDOW=0` they check
these cases:

- `wifi-ipv6-nat66` refuses a frozen igc2 and an unreadable counter. It
  still confirms with igc0 and igc3 frozen.
- `lab-igc1` confirms with igc3 frozen.
- `lab-final` refuses a frozen igc3 with no ARP entry, an incomplete or
  expired entry, the camera's entry on the wrong port, and an entry for
  another address. It accepts a frozen igc3 when `10.40.0.15` has a live
  entry on igc3. A frozen igc2 still refuses then.

The fixture went red first (`unexpected success: confirm trial0002
services-checked`) and green with the check wired in. Not deployed yet.
It goes live only through the guarded `RouterTrial` flow, with approval.
