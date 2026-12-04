#!/bin/sh
# git.buetow.org: forge-neutral project URLs and Go vanity import paths
# (gonf/frontends/govanity.go).
#
# httpd hands every git.buetow.org/<name>[/<rest>] request to this CGI
# through slowcgi, chrooted to /var/www. Only shell builtins are used: the
# chroot holds a copy of the static /bin/sh (OpenBSD ksh) and nothing else,
# so output goes through ksh's print builtin (printf is /usr/bin/printf).
#
#   ?go-get=1        -> 200 page whose go-import/go-source meta tags map
#                       git.buetow.org/<name> to $FORGE/<name> (the go
#                       command needs this page: a redirect to the forge
#                       would announce github.com/snonux/<name> and fail
#                       the go-import prefix check)
#   everything else  -> 302 to $FORGE/<name>[/<rest>][?<query>], so blog
#                       links (/blob/..., /tree/...) keep their target and
#                       `git clone https://git.buetow.org/<name>` follows
#                       the redirect of its /info/refs request. A <rest>
#                       that is not a forge route (a Go package path such as
#                       /internal/foo) goes to tree/HEAD/<rest>.
#
# No list of projects: any well-formed <name> maps to the same name on the
# forge. Moving the forge means changing FORGE below (and, for a forge with
# other routes than GitHub's, FORGE_ROUTES).

FORGE=https://github.com/snonux
HOST=git.buetow.org

notfound() {
	print -n 'Status: 404 Not Found\r\nContent-Type: text/plain\r\n\r\nnot found\n'
	exit 0
}

# REQUEST_URI is the raw (still percent-encoded) path plus ?query; it is
# reused verbatim in the Location header, so it may only hold URL characters
# and never CR, LF, quotes, spaces or backslashes (print interprets those).
case $REQUEST_URI in
*[!A-Za-z0-9._~/%+=:@,\;!\&?-]*) notfound ;;
esac
path=${REQUEST_URI%%\?*}
path=${path#/}
name=${path%%/*}
rest=${path#"$name"}
rest=${rest#/}

# Repository names only: no empty name, no leading dot, nothing outside
# [A-Za-z0-9._-].
case $name in
'' | .* | *[!A-Za-z0-9._-]*) notfound ;;
esac

# No dot segments in <rest>, raw or percent-encoded: a client that resolves
# them after the redirect (curl --path-as-is) would leave $FORGE/<name> for
# elsewhere on the forge (security review, 2026-12-04).
case /$rest/ in
*/./* | */../* | *%2[eE]*) notfound ;;
esac

module=$HOST/${name%.git}
repo=$FORGE/${name%.git}

case "&$QUERY_STRING&" in
*'&go-get=1&'*)
	print -n 'Content-Type: text/html; charset=utf-8\r\n\r\n'
	print '<!DOCTYPE html>\n<html>\n<head>'
	print "<meta name=\"go-import\" content=\"$module git $repo\">"
	print "<meta name=\"go-source\" content=\"$module $repo $repo/tree/HEAD{/dir} $repo/blob/HEAD{/dir}/{file}#L{line}\">"
	print "<title>$module</title>\n</head>\n<body>"
	print "<p>Go module <code>$module</code> lives at <a href=\"$repo\">$repo</a>.</p>"
	print '</body>\n</html>'
	exit 0
	;;
esac

# GitHub's own routes under a repository (and git's smart-HTTP endpoints)
# pass through unchanged; anything else is a path inside the default branch.
case ${rest%%/*} in
'' | blob | tree | raw | blame | commit | commits | compare | releases | tags | \
	archive | issues | pull | pulls | wiki | actions | info | git-upload-pack | \
	git-receive-pack) ;;
*) rest=tree/HEAD/$rest ;;
esac

location=$FORGE/$name
[ -n "$rest" ] && location=$location/$rest
case $REQUEST_URI in
*\?*) location=$location?${REQUEST_URI#*\?} ;;
esac
print -n "Status: 302 Found\r\nLocation: $location\r\nContent-Type: text/plain\r\n\r\n$location\n"
