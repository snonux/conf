package freebsd

import (
	"fmt"
	"strings"

	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Zrepl manages zrepl on the f-hosts (f3s-storage skill, references/zrepl.md):
// the package, /usr/local/etc/zrepl/zrepl.yml and the service. Until
// 2026-09-25 each zrepl.yml was a hand-written file (task hk2); the live
// files, not the blog posts, were the source of truth for the template:
//   - f0 pushes zdata/enc/nfsdata to f1 every minute (f0_to_f1_nfsdata);
//   - f1 is its sink (zdata/sink);
//   - f3 pushes the freebsd and rocky VM datasets to f2 every 10 minutes
//     (f3_to_f2_freebsd; the name predates the rocky VM);
//   - f2 is that sink (zdata/sink, moved off zroot on 2026-10-17);
//   - every host runs the local_zfs_snapshots snap job (daily at 12:00),
//     excluding the datasets a push job or sink already snapshots. It ran at
//     03:00 until 2026-09-26, but f0-f3 are powered off most nights (see
//     Periodic) and zrepl's cron snapshotter does not catch up a missed
//     run: f1's newest zroot snapshot was from 2026-08-20. Noon is after
//     the ~10:00 wake-up and before the afternoon periodic/scrub hours.
//
// The file is rendered on the controller from the host's ZreplJobs and the
// template f3s/freebsd-hosts/zrepl/zrepl.yml.tmpl, validated on the host
// with "zrepl configcheck" before it replaces the live file (a failing check
// leaves the live file alone), and zrepl is restarted only when the file
// changed. The restart drops a replication step in flight; zrepl resumes it
// (resumable receives) on the next interval, and the sink side just sees the
// push reconnect.
//
// The package's logging hooks stay as the pkg installed them:
// /usr/local/etc/newsyslog.conf.d/zrepl.conf is the pkg's example
// (share/examples/zrepl/newsyslog.conf) byte for byte, and the weekly
// periodic script 500.zrepl is part of the package.
//
// Register with OnCluster(cluster.NameFreeBSD); every f-host carries a
// ZreplJobs.
type Zrepl struct {
	RequiresRoot
}

const zreplConf = "/usr/local/etc/zrepl/zrepl.yml"

// ZreplJobs is a FreeBSD host's zrepl setup (host data, see gonf/cluster):
// at most one of Push and Sink, plus the filter of the local snap job.
type ZreplJobs struct {
	Push *ZreplPush
	Sink *ZreplSink
	// Snap is the local_zfs_snapshots filesystems filter, in file order.
	Snap []ZreplFilesystem
}

// ZreplPush is a push job: an encrypted (raw) send of Filesystems to the
// sink at Address, snapshotted every Interval and pruned on both sides by
// Grid (plus the last 10 snapshots).
type ZreplPush struct {
	Name        string
	Peer        string // the sink host's inventory name, for the comment
	Address     string // the sink's WireGuard ip:port
	Filesystems []string
	Interval    string // zrepl duration, e.g. "1m", "10m"
	Grid        string
}

// ZreplSink is a sink job serving one push client on Listen (the host's
// WireGuard ip:port) and receiving below RootFS.
type ZreplSink struct {
	Listen     string
	ClientIP   string
	ClientName string
	RootFS     string
}

// ZreplFilesystem is one entry of a filesystems filter ("zroot<": true).
type ZreplFilesystem struct {
	Pattern string
	Include bool
}

// zreplTemplateData is zrepl.yml.tmpl's root. RenderTemplate passes data
// through JSON, so it carries the values the template prints, already
// derived (the host name, the interval comment), rather than methods.
type zreplTemplateData struct {
	Push *zreplPushData
	Sink *zreplSinkData
	Snap []ZreplFilesystem
}

type zreplPushData struct {
	ZreplPush
	IntervalNote string
}

type zreplSinkData struct {
	ZreplSink
	Self string
}

// zreplTemplateDataFor derives the template root of host's jobs.
func zreplTemplateDataFor(host string, jobs ZreplJobs) zreplTemplateData {
	data := zreplTemplateData{Snap: jobs.Snap}
	if jobs.Push != nil {
		data.Push = &zreplPushData{ZreplPush: *jobs.Push, IntervalNote: intervalNote(jobs.Push.Interval)}
	}
	if jobs.Sink != nil {
		data.Sink = &zreplSinkData{ZreplSink: *jobs.Sink, Self: host}
	}
	return data
}

// intervalNote spells a minute interval out for the comment next to it:
// "1m" is "every minute", "10m" is "every 10 minutes". Any other duration
// is quoted as is.
func intervalNote(interval string) string {
	minutes, ok := strings.CutSuffix(interval, "m")
	switch {
	case !ok || minutes == "":
		return "every " + interval
	case minutes == "1":
		return "every minute"
	default:
		return "every " + minutes + " minutes"
	}
}

// renderZrepl renders host's zrepl.yml.
func renderZrepl(host string, jobs ZreplJobs) (string, error) {
	if jobs.Push != nil && jobs.Sink != nil {
		return "", fmt.Errorf("zrepl on %s: a host is either a push source or a sink, not both", host)
	}
	rendered, err := RenderTemplate(paths.FHostAsset("zrepl/zrepl.yml.tmpl"), zreplTemplateDataFor(host, jobs))
	if err != nil {
		return "", fmt.Errorf("render zrepl.yml.tmpl for %s: %w", host, err)
	}
	return rendered, nil
}

// Package installs zrepl on the f-hosts.
func (Zrepl) Package() {
	Packages("zrepl")
}

// DescConfig returns the description for zrepl.yml and the service.
func (Zrepl) DescConfig() string {
	return "zrepl.yml per f-host (push/sink + local snap job), zrepl configcheck before install, restart zrepl on change"
}

// OptsConfig records the package (and /usr/local/etc/zrepl) first.
func (Zrepl) OptsConfig() TaskOptions {
	return TaskOptions{Needs(Zrepl.Package)}
}

// Config installs the rendered zrepl.yml and keeps zrepl enabled and
// running (zrepl_enable="YES", as all four hosts had it). WithValidation
// runs "zrepl configcheck" on a candidate next to the live file; a failing
// check keeps the live file and fires no restart.
//
// The rc script sends every line to syslog at one priority, "alert" by
// default. That put thousands of lines an hour into /var/log/messages, the
// console and the kernel's message buffer, so a lost network link or a panic
// was rotated away within hours (task 3f5). At "info" they reach only
// /var/log/zrepl.log, through the package's syslog.d file.
func (Zrepl) Config() {
	EachHostNamed(func(host string, jobs ZreplJobs) {
		conf := File(zreplConf, WithContentFrom(renderZrepl(host, jobs)),
			WithValidation("zrepl", List("configcheck", "--config", CandidatePath)),
			RootOwned)
		priority := File(rcConf, WithShellVar("zrepl_priority", "info"), RootOwned, WithName("rc-conf-zrepl"))
		Service("zrepl", WithRestart, OnChange(conf, priority))
	})
}
