#!/usr/bin/sh
# Refresh dserver keys without following daemon-controlled destinations.
# Keep this portable body identical in the four package variants.
set -eu
umask 077
PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin
SHELL=/bin/sh
export PATH SHELL

RUNDIR=/var/run/dserver
CACHEDIR=$RUNDIR/cache
CACHE_ROOT=yes
DSERVER_GROUP=dserver

_fail() { echo "dserver key cache: $*" >&2; exit 1; }
[ "$(id -u)" -eq 0 ] || _fail 'must run as root'
groupid=$(id -g "$DSERVER_GROUP")

# stat defaults to lstat on both GNU and BSD systems.
case $(uname -s) in
    Linux) _stat() { stat -c '%u:%g:%a:%h' "$1"; } ;;
    *) _stat() { stat -f '%u:%g:%Lp:%l' "$1"; } ;;
esac

_secure_dir() {
    path=$1
    if [ ! -e "$path" ] && [ ! -L "$path" ]; then
        # mkdir is exclusive: fail if another process creates the path.
        mkdir -m 700 "$path"
        chown "root:$DSERVER_GROUP" "$path"
        chmod 750 "$path"
    fi
    [ ! -L "$path" ] && [ -d "$path" ] || _fail "unsafe directory: $path"
    metadata=$(_stat "$path")
    case $metadata in
        "0:$groupid:750:"*) ;;
        *) _fail "unsafe ownership/mode: $path; see the 3n3 rollout runbook" ;;
    esac
}

# Never repair a daemon-owned tree with recursive chown/chmod: an attacker
# could rename entries underneath those operations. Migrate it while stopped.
_secure_dir "$RUNDIR"
_secure_dir "$CACHEDIR"
lock=$RUNDIR/key-cache.lock
# The daemon's start and the periodic job can start a refresh at the same
# moment (a systemd timer catches up at boot). Wait a bounded time for the
# other refresh; a lock that is still held after that belongs to a hung
# refresh or is stale, and is reported. DSERVER_KEY_CACHE_LOCK_WAIT (seconds,
# digits only) shortens the wait for tests.
lockwait=${DSERVER_KEY_CACHE_LOCK_WAIT:-300}
case $lockwait in
    *[!0-9]*) _fail 'DSERVER_KEY_CACHE_LOCK_WAIT must be a number of seconds' ;;
esac
waited=0
until mkdir -m 700 "$lock" 2>/dev/null; do
    # Only an existing lock is worth waiting for. Otherwise try once more,
    # so mkdir shows its real error (read-only or full file system); if a
    # third refresh took the lock in between, keep waiting.
    if [ ! -e "$lock" ] && [ ! -L "$lock" ]; then
        mkdir -m 700 "$lock" && break
        [ -e "$lock" ] || [ -L "$lock" ] || _fail "cannot create the lock $lock"
    fi
    [ "$waited" -lt "$lockwait" ] ||
        _fail "lock held for ${lockwait}s: a refresh hangs, or the lock is stale ($lock)"
    sleep 1
    waited=$((waited + 1))
done
stage=
_cleanup() {
    [ -z "$stage" ] || rm -rf "$stage"
    rmdir "$lock"
}
trap _cleanup EXIT
trap 'exit 1' HUP INT TERM
stage=$(mktemp -d "$CACHEDIR/.refresh.XXXXXXXXXX")

_source_ok() {
    [ ! -L "$home_dir" ] && [ ! -L "$home_dir/.ssh" ] &&
        [ ! -L "$keysfile" ] && [ -f "$keysfile" ] || return 1
    source_metadata=$(_stat "$keysfile") || return 1
    # A single link also rejects borrowed hardlinks to other users' files.
    case $source_metadata in "$userid:"*":1") return 0 ;; esac
    return 1
}

_cache_keys() {
    remoteuser=$1
    home_dir=$2
    # Restrict names before embedding the path in su's command string.
    case $remoteuser in ''|-*|*[!a-zA-Z0-9_.-]*) return ;; esac
    userid=$(id -u "$remoteuser" 2>/dev/null) || return 0
    keysfile=$home_dir/.ssh/authorized_keys
    _source_ok || return 0
    cachefile=$stage/$remoteuser.authorized_keys
    # The source user, never root, opens the mutable source path. A swap
    # after validation can therefore read only what that user can read.
    if su -m "$remoteuser" -c "exec /bin/cat '$keysfile'" >"$cachefile"; then
        if _source_ok; then
            chown "root:$DSERVER_GROUP" "$cachefile"
            chmod 640 "$cachefile"
            return 0
        fi
    fi
    rm -f "$cachefile"
}

if [ "$CACHE_ROOT" = yes ]; then
    _cache_keys root /root
fi
for home_dir in /home/*; do
    [ -d "$home_dir" ] || continue
    remoteuser=${home_dir##*/}
    # /home/root must not replace the genuine root cache.
    [ "$remoteuser" != root ] || continue
    _cache_keys "$remoteuser" "$home_dir"
done

# Protected directories make rename safe. Reject directories rather than
# letting mv move the candidate inside one. Symlinks/hardlinks are replaced,
# never opened, chowned or chmodded. Invalid/deleted sources revoke old keys.
for cachefile in "$CACHEDIR"/*.authorized_keys; do
    [ -e "$cachefile" ] || [ -L "$cachefile" ] || continue
    [ ! -d "$cachefile" ] || _fail "directory in cache: $cachefile"
    name=${cachefile##*/}
    if [ ! -f "$stage/$name" ]; then
        rm -f "$cachefile"
    fi
done
for cachefile in "$stage"/*.authorized_keys; do
    [ -f "$cachefile" ] || continue
    target=$CACHEDIR/${cachefile##*/}
    # Atomic replacement leaves readers with the previous or new file.
    mv -f "$cachefile" "$target"
done
