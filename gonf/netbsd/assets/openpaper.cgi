#!/bin/sh
# One random landscape JPEG for the two reserved OpenPaper L frames.
#
# bozohttpd runs this as _httpd. Pictures live in
# /var/openpaper/openpaper-l/landscape, outside the docroot: f3s.buetow.org
# is a symlink onto /var/www/html, so a file placed there would be public.
# sync_openpaper.sh publishes that tree. This script only reads it.
#
# /var/openpaper/frames is one address per line, written by gonf from the
# same constants as the lab-final PF permit. Any other REMOTE_ADDR, including
# the public relayd path (a WireGuard frontend address), is 403.
#
# Header values are untrusted. They are stripped and capped, then compared
# or logged as plain strings. They never become a path, a glob or an eval.

set -eu
LC_ALL=C
export LC_ALL

ROOT=/var/openpaper/openpaper-l/landscape
ALLOW=/var/openpaper/frames
LOG=/var/openpaper/log/access.log

# sanitize keeps printable ASCII except space, and at most 120 characters.
# Space is dropped so a header value cannot add a field to the log line.
sanitize() {
	s=$(printf '%s' "$1" | /usr/bin/tr -cd '[:graph:]' | /usr/bin/cut -c1-120)
	printf '%s' "$s"
}

# shown is a log field. An empty value becomes a dash so the line stays aligned.
shown() {
	s=$(sanitize "$1")
	if [ -z "$s" ]; then
		printf '%s' '-'
	else
		printf '%s' "$s"
	fi
}

# etag_token is If-None-Match with one pair of quotes and a weak prefix
# removed. The result is compared to a stat token; it is not a filename.
etag_token() {
	t=$(sanitize "$1")
	t=${t#W/}
	t=${t#\"}
	t=${t%\"}
	printf '%s' "$t"
}

# allowed is true when addr is a non-comment line of the gonf allowlist.
allowed() {
	addr=$1
	[ -n "$addr" ] || return 1
	[ -f "$ALLOW" ] || return 1
	while IFS= read -r line || [ -n "$line" ]; do
		case $line in
		'' | \#*) continue ;;
		esac
		[ "$line" = "$addr" ] && return 0
	done <"$ALLOW"
	return 1
}

# log_request appends one line. The fourth argument is 1 only after the
# allowlist has passed: a 403 is reachable from the public URL, and logging
# its headers would let anyone grow the file. A full disk must not turn a
# good response into a 500, so a write failure is ignored.
log_request() {
	addr=$1
	code=$2
	etag=$3
	{
		printf '%s %s %s %s' \
			"$(/bin/date -u +%Y-%m-%dT%H:%M:%SZ)" \
			"$(shown "$addr")" "$code" "$(shown "$etag")"
		if [ "${4:-}" = 1 ]; then
			/usr/bin/env | while IFS= read -r line; do
				case $line in
				HTTP_IF_NONE_MATCH=* | HTTP_X_OPENPAPER_*)
					key=${line%%=*}
					val=${line#*=}
					printf ' %s=%s' "$(shown "$key")" "$(shown "$val")"
					;;
				esac
			done
		fi
		printf '\n'
	} >>"$LOG" 2>/dev/null || true
}

# fail prints a CGI status and exits 0. A non-zero exit becomes 500.
# Content-Length is required: relayd treats an HTTP/1.1 body of unknown
# length as a backend failure and replaces it with its own 500 page.
fail() {
	body=$2
	printf 'Status: %s\nContent-Type: text/plain\nContent-Length: %s\nCache-Control: no-store\n\n%s\n' \
		"$1" "$((${#body} + 1))" "$body"
	exit 0
}

# not_modified is the fallback when every readable file has this ETag.
# No body, and no Content-Length: on a 304 that field would be the
# representation's length, not zero. Relayd never sees this status. A
# client outside the allowlist is already 403, and that response does
# carry Content-Length so relayd does not replace it with a 500.
not_modified() {
	printf 'Status: 304 Not Modified\nCache-Control: no-store\nETag: "%s"\n\n' "$1"
	exit 0
}

# file_etag is size-mtime-inode. Replacing a file changes it.
file_etag() {
	/usr/bin/stat -f '%z-%m-%i' "$1" 2>/dev/null
}

# write_list stores readable JPEGs, one path per line. Empty is a failure.
write_list() {
	out=$1
	: >"$out"
	if [ ! -d "$ROOT" ]; then
		return 1
	fi
	/usr/bin/find "$ROOT" -type f -name '*.jpg' 2>/dev/null |
		while IFS= read -r f; do
			[ -r "$f" ] || continue
			/usr/bin/stat -f '%z' "$f" >/dev/null 2>&1 || continue
			printf '%s\n' "$f"
		done >"$out"
	# The test is inside if, so an empty list returns 1 instead of tripping set -e.
	if [ -s "$out" ]; then
		return 0
	fi
	return 1
}

# line_no prints line n. n is a jot result, checked so it cannot be a sed command.
line_no() {
	n=$2
	case $n in
	'' | *[!0-9]*) return 1 ;;
	esac
	/usr/bin/sed -n "${n}p" "$1"
}

# pick chooses a JPEG whose ETag is not prev. A few random tries, then one
# scan, so 304 means the library has nothing else rather than an unlucky draw.
pick() {
	list=$1
	prev=$2
	n=$(/usr/bin/wc -l <"$list" | /usr/bin/tr -d ' ')
	i=0
	while [ "$i" -lt 8 ]; do
		# A failed jot falls through to the scan. Returning here would
		# make main answer 304 without having looked at the files.
		k=$(/usr/bin/jot -r 1 1 "$n") || break
		f=$(line_no "$list" "$k") || {
			i=$((i + 1))
			continue
		}
		e=$(file_etag "$f") || {
			i=$((i + 1))
			continue
		}
		if [ -z "$prev" ] || [ "$e" != "$prev" ]; then
			printf '%s\n' "$f"
			return 0
		fi
		i=$((i + 1))
	done
	while IFS= read -r f; do
		e=$(file_etag "$f") || continue
		if [ -z "$prev" ] || [ "$e" != "$prev" ]; then
			printf '%s\n' "$f"
			return 0
		fi
	done <"$list"
	return 1
}

# close_jpeg drops the picture descriptor when it is open. command exec
# so a descriptor that was never opened does not abort the shell: a failed
# redirection on the special builtin exits before the caller can send 503.
close_jpeg() {
	command exec 3<&- 2>/dev/null || true
}

# unavailable is a 503 after the descriptor, if any, has been closed.
unavailable() {
	close_jpeg
	log_request "$1" 503 - 1
	fail "503 Service Unavailable" empty
}

# send_jpeg opens the file before any header. stat of that descriptor,
# not of the path, supplies both the ETag and Content-Length: a sync can
# replace the path between the two, and the open descriptor keeps the
# bytes this response sends. command exec, not bare exec: a failed
# redirection on the special builtin exits the shell before || runs, and
# bozohttpd then turns that into a 500 with no Content-Length.
send_jpeg() {
	addr=$1
	file=$2
	command exec 3<"$file" 2>/dev/null || unavailable "$addr"
	etag=$(/usr/bin/stat -f '%z-%m-%i' <&3) || unavailable "$addr"
	size=${etag%%-*}
	case $size in
	'' | *[!0-9]*) unavailable "$addr" ;;
	esac
	log_request "$addr" 200 "$etag" 1
	printf 'Status: 200 OK\nContent-Type: image/jpeg\nContent-Length: %s\nCache-Control: no-store\nETag: "%s"\n\n' \
		"$size" "$etag"
	/bin/cat <&3
	close_jpeg
}

main() {
	addr=${REMOTE_ADDR:-}
	if ! allowed "$addr"; then
		log_request "$addr" 403 -
		fail "403 Forbidden" forbidden
	fi
	case ${REQUEST_METHOD:-} in
	GET) ;;
	*)
		log_request "$addr" 405 - 1
		fail "405 Method Not Allowed" method
		;;
	esac
	list=$(/usr/bin/mktemp /var/openpaper/log/pick.XXXXXX) || {
		log_request "$addr" 503 - 1
		fail "503 Service Unavailable" empty
	}
	trap 'rm -f "$list"' EXIT
	if ! write_list "$list"; then
		log_request "$addr" 503 - 1
		fail "503 Service Unavailable" empty
	fi
	prev=$(etag_token "${HTTP_IF_NONE_MATCH:-}")
	if picked=$(pick "$list" "$prev"); then
		send_jpeg "$addr" "$picked"
		return
	fi
	# 304 only when the client named an ETag and the scan found nothing
	# else. No ETag means the draw failed or the files vanished; a 304
	# would tell that client to reuse a response it never stored.
	if [ -z "$prev" ]; then
		log_request "$addr" 503 - 1
		fail "503 Service Unavailable" empty
	fi
	log_request "$addr" 304 "$prev" 1
	not_modified "$prev"
}

main
