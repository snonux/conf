package cluster

import "git.buetow.org/conf/gonf/freebsd"

// Per-host zrepl jobs and ZFS key datasets of the f-hosts (task hk2),
// attached in registerFreeBSD. The values are the live ones of 2026-09-25
// (f3s-storage skill, references/zrepl.md and usb-keys.md): the blog's
// zrepl config is outdated (its f0_to_f1_freebsd job is gone; the freebsd VM
// moved to f3). Replication runs over the WireGuard mesh (192.168.2.13N).

// zreplLocalSnap is the local_zfs_snapshots filter entry every host starts
// with; the per-host lists append exclusions of datasets a push job or sink
// snapshots itself.
var zreplLocalSnap = freebsd.ZreplFilesystem{Pattern: "zroot<", Include: true}

// f0 pushes the NFS dataset to f1 every minute.
var (
	f0Zrepl = freebsd.ZreplJobs{
		Push: &freebsd.ZreplPush{
			Name:        "f0_to_f1_nfsdata",
			Peer:        "f1",
			Address:     "192.168.2.131:8888",
			Filesystems: []string{"zdata/enc/nfsdata"},
			Interval:    "1m",
			Grid:        "24x1h | 14x1d | 6x30d",
		},
		Snap: []freebsd.ZreplFilesystem{zreplLocalSnap},
	}
	f0Keys = freebsd.KeyDatasets{
		Datasets: []string{"zdata/enc", "zdata/enc/nfsdata", "zroot/bhyve", "zroot/garage"},
	}
)

// f1 receives f0's NFS dataset. The sink is an encryption root of its own
// (raw receive) and is unlocked with f0's key.
var (
	f1Zrepl = freebsd.ZreplJobs{
		Sink: &freebsd.ZreplSink{
			Listen: "192.168.2.131:8888", ClientIP: "192.168.2.130", ClientName: "f0",
			RootFS: "zdata/sink",
		},
		Snap: []freebsd.ZreplFilesystem{zreplLocalSnap},
	}
	f1Keys = freebsd.KeyDatasets{
		Datasets: []string{"zdata/enc", "zroot/bhyve", "zroot/garage", "zdata/sink/f0/zdata/enc/nfsdata"},
		SinkKeys: []freebsd.SinkKey{{
			Dataset: "zdata/sink/f0/zdata/enc/nfsdata",
			KeyFile: "/keys/f0.lan.buetow.org:zdata.key",
		}},
	}
)

// f2 (removed from the cluster on 2026-12-25 due to a hardware defect, so these
// runs fail while it is off) receives f3's VM datasets below zdata/sink. The sink
// moved off zroot on 2026-10-17 after backup snapshots filled the OS/active-VM pool.
// Raw-received VM datasets are unlocked at boot with f3's bhyve key;
// the local snapshot job excludes the sink so only the push job prunes it.
var (
	f2Zrepl = freebsd.ZreplJobs{
		Sink: &freebsd.ZreplSink{
			Listen: "192.168.2.132:8888", ClientIP: "192.168.2.133", ClientName: "f3",
			RootFS: "zdata/sink",
		},
		Snap: []freebsd.ZreplFilesystem{
			zreplLocalSnap,
			{Pattern: "zdata<", Include: true},
			{Pattern: "zdata/sink<", Include: false},
		},
	}
	f2Keys = freebsd.KeyDatasets{
		Datasets: []string{"zdata/enc", "zroot/bhyve", "zroot/garage",
			"zdata/sink/f3/zroot/bhyve/freebsd", "zdata/sink/f3/zroot/bhyve/rocky",
			"zdata/sink/f3/zroot/bhyve/homelabfs-lab",
			"zdata/sink/f3/zroot/bhyve/homelabfs-lab/hfs-test0",
			"zdata/sink/f3/zroot/bhyve/homelabfs-lab/hfs-test1",
			"zdata/sink/f3/zroot/bhyve/homelabfs-lab/hfs-test2"},
		// Both f3 VM sinks are their own encryption roots, keyed with f3's
		// bhyve key (verified with zfs load-key -n on 2026-09-25). The rocky
		// sink was keylocation=prompt and never unlocked at boot until then.
		// Each lab dataset is also a separate raw-received encryption root
		// (2026-10-25); new descendants need inventory entries after receipt.
		SinkKeys: []freebsd.SinkKey{{
			Dataset: "zdata/sink/f3/zroot/bhyve/freebsd",
			KeyFile: "/keys/f3.lan.buetow.org:bhyve.key",
		}, {
			Dataset: "zdata/sink/f3/zroot/bhyve/rocky",
			KeyFile: "/keys/f3.lan.buetow.org:bhyve.key",
		}, {
			Dataset: "zdata/sink/f3/zroot/bhyve/homelabfs-lab",
			KeyFile: "/keys/f3.lan.buetow.org:bhyve.key",
		}, {
			Dataset: "zdata/sink/f3/zroot/bhyve/homelabfs-lab/hfs-test0",
			KeyFile: "/keys/f3.lan.buetow.org:bhyve.key",
		}, {
			Dataset: "zdata/sink/f3/zroot/bhyve/homelabfs-lab/hfs-test1",
			KeyFile: "/keys/f3.lan.buetow.org:bhyve.key",
		}, {
			Dataset: "zdata/sink/f3/zroot/bhyve/homelabfs-lab/hfs-test2",
			KeyFile: "/keys/f3.lan.buetow.org:bhyve.key",
		}},
	}
)

// f3 pushes development VMs and the complete HomelabFS lab to f2 every 10 minutes.
var (
	f3Zrepl = freebsd.ZreplJobs{
		Push: &freebsd.ZreplPush{
			Name:        "f3_to_f2_freebsd",
			Peer:        "f2",
			Address:     "192.168.2.132:8888",
			Filesystems: []string{"zroot/bhyve/freebsd", "zroot/bhyve/rocky", "zroot/bhyve/homelabfs-lab<"},
			Interval:    "10m",
			Grid:        "24x1h | 14x1d",
		},
		Snap: []freebsd.ZreplFilesystem{
			zreplLocalSnap,
			{Pattern: "zroot/bhyve/freebsd", Include: false},
			{Pattern: "zroot/bhyve/rocky", Include: false},
			{Pattern: "zroot/bhyve/homelabfs-lab<", Include: false},
			// Throwaway data of the HomelabFS canary (2026-12-25): no job may
			// snapshot it. Snapshots would keep deleted test data for months
			// and block the removal of the run's dataset; the canary's setup
			// refuses to start while a job selects it.
			{Pattern: "zroot/hfs-canary<", Include: false},
		},
	}
	// zroot/garage came with f2's Garage node on 2026-12-25.
	f3Keys = freebsd.KeyDatasets{Datasets: []string{"zroot/bhyve", "zroot/garage"}}
)
