#!/usr/bin/perl
# check_status_file: Gogios plugin for a host's status file, a small JSON
# document that the host serves over WireGuard (written by
# gonf/rocky/assets/pi-status). Installed by gonf (frontends_gogios).
#
#   check_status_file --url URL --host NAME --mode health|alerts
#                     [--timeout SECONDS] [--now EPOCH]
#
# The Gogios pages are public, so the output is only a fixed reason word,
# plus the file's age in health mode while it is within bounds (at most
# 600 s). Nothing else from the file is ever printed, also not in errors,
# and warnings are discarded. Exit codes are Nagios':
# 0 OK, 2 CRITICAL, 3 UNKNOWN.
#
# health: CRITICAL "unreachable" (no connection, timeout), "http" (not 200,
#   redirects included), "invalid" (empty, oversized, unparsable, wrong
#   schema or host, a missing or mistyped field), "stale" (older than
#   10 min), "future" (more than 5 min ahead) or "failed" (a health item is
#   false; its name is not printed). CRITICAL, not UNKNOWN: Gogios mails
#   only CRITICAL at once.
# alerts: CRITICAL "attention" while alerts.active is true in a file of the
#   right schema and host, even when the file is stale or a health item
#   failed. OK when it is false and the whole file is valid and fresh.
#   UNKNOWN otherwise: the data cannot be trusted, and health pages for it.
# Both: an internal error (bad arguments, a crash) is CRITICAL "error",
#   because health cannot notice a broken alerts check. The 8 s run limit
#   ends a slow fetch inside HTTP::Tiny, which reports it like a timeout:
#   "unreachable" in health, UNKNOWN "unknown" in alerts. Outside the fetch
#   it is an "error".
#
# Only base perl modules: fishfinger has no python3. --now is for tests.
use strict;
use warnings;
use B ();
use Getopt::Long ();
use HTTP::Tiny ();
use JSON::PP ();

use constant {
    OK => 0, CRITICAL => 2, UNKNOWN => 3,
    SCHEMA => 1, MAX_BYTES => 65536, MAX_DEPTH => 8,
    MAX_AGE => 600, MAX_AHEAD => 300, RUN_LIMIT => 8,
};

# finish prints one fixed line and exits; it is the only output.
sub finish {
    my ($code, $reason, $age) = @_;
    my $label = $code == OK ? 'OK' : $code == UNKNOWN ? 'UNKNOWN' : 'CRITICAL';
    print "$label: $reason", (defined $age ? " (age ${age}s)" : ''), "\n";
    exit $code;
}

# fetch returns the body, or undef and a reason word.
sub fetch {
    my ($url, $timeout) = @_;
    my $http = HTTP::Tiny->new(timeout => $timeout, max_size => MAX_BYTES,
        max_redirect => 0, agent => 'check_status_file');
    my $res = $http->get($url);
    my $content = $res->{content} // '';
    if ($res->{status} == 599) {
        # HTTP::Tiny reports an oversized body as an internal 599 too.
        return (undef, 'invalid') if $content =~ /exceeds the maximum/;
        return (undef, 'unreachable');
    }
    return (undef, 'http') if $res->{status} != 200;
    return (undef, 'invalid') if $content eq '' || length($content) > MAX_BYTES;
    return ($content, undef);
}

# is_count: a JSON integer >= 0 (not a string, float or boolean).
sub is_count {
    my ($v) = @_;
    return 0 if !defined $v || ref $v;
    my $flags = B::svref_2object(\$v)->FLAGS;
    return 0 if !($flags & B::SVp_IOK) || ($flags & (B::SVp_POK | B::SVp_NOK));
    return $v >= 0;
}

sub is_text { my ($v) = @_; return defined $v && !ref $v && !is_count($v) }

# decode returns the top-level object, or undef.
sub decode {
    my ($body) = @_;
    my $doc = eval { JSON::PP->new->utf8->max_depth(MAX_DEPTH)->decode($body) };
    return ref $doc eq 'HASH' ? $doc : undef;
}

# ours: the document claims the expected schema and host.
sub ours {
    my ($doc, $host) = @_;
    return is_count($doc->{schema}) && $doc->{schema} == SCHEMA
        && is_text($doc->{host}) && $doc->{host} eq $host;
}

# valid: every field the checks read is present and well typed.
sub valid {
    my ($doc, $host) = @_;
    return 0 unless ours($doc, $host) && is_count($doc->{generated_at});
    my $health = $doc->{health};
    return 0 unless ref $health eq 'HASH' && %$health;
    return 0 if grep { !JSON::PP::is_bool($_) } values %$health;
    my $alerts = $doc->{alerts};
    return 0 unless ref $alerts eq 'HASH' && JSON::PP::is_bool($alerts->{active});
    return 0 unless is_count($alerts->{count}) && exists $alerts->{last_at};
    return 0 if defined $alerts->{last_at} && !is_count($alerts->{last_at});
    return ref $alerts->{recent} eq 'ARRAY';
}

sub health {
    my ($opt) = @_;
    my ($body, $why) = fetch($opt->{url}, $opt->{timeout});
    finish(CRITICAL, $why) if $why;
    my $doc = decode($body);
    finish(CRITICAL, 'invalid') unless $doc && valid($doc, $opt->{host});
    my $age = $opt->{now} - $doc->{generated_at};
    # No age when stale: it would be an unbounded number from the file.
    finish(CRITICAL, 'stale') if $age > MAX_AGE;
    finish(CRITICAL, 'future') if -$age > MAX_AHEAD;
    finish(CRITICAL, 'failed', $age < 0 ? 0 : $age) if grep { !$_ } values %{$doc->{health}};
    finish(OK, 'ok', $age < 0 ? 0 : $age);
}

sub alerts {
    my ($opt) = @_;
    my ($body, $why) = fetch($opt->{url}, $opt->{timeout});
    finish(UNKNOWN, 'unknown') if $why;
    my $doc = decode($body);
    finish(UNKNOWN, 'unknown') unless $doc;
    my $alerts = $doc->{alerts};
    my $active = ref $alerts eq 'HASH' && JSON::PP::is_bool($alerts->{active}) && $alerts->{active};
    finish(CRITICAL, 'attention') if $active && ours($doc, $opt->{host});
    finish(UNKNOWN, 'unknown') unless valid($doc, $opt->{host});
    my $age = $opt->{now} - $doc->{generated_at};
    finish(UNKNOWN, 'unknown') if $age > MAX_AGE || -$age > MAX_AHEAD;
    finish(OK, 'ok');
}

sub main {
    my %opt = (timeout => 5, now => time);
    Getopt::Long::Configure('no_ignore_case', 'no_auto_abbrev');
    Getopt::Long::GetOptions(\%opt, 'url=s', 'host=s', 'mode=s', 'timeout=i', 'now=i')
        or die "usage\n";
    die "usage\n" if @ARGV || !$opt{url} || !$opt{host} || !$opt{mode};
    die "usage\n" if $opt{timeout} < 1 || $opt{timeout} >= RUN_LIMIT;
    return health(\%opt) if $opt{mode} eq 'health';
    return alerts(\%opt) if $opt{mode} eq 'alerts';
    die "usage\n";
}

$SIG{__WARN__} = sub { };
$SIG{ALRM} = sub { die "run limit\n" };
alarm RUN_LIMIT;
eval { main() };
# finish() exits, so only a die (bad arguments, a crash, the run limit)
# gets here. Its message is not printed.
print "CRITICAL: error\n";
exit CRITICAL;
