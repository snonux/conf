#!/bin/sh
# Go vanity import paths for git.buetow.org (gonf/frontends/govanity.go).
#
# httpd hands every git.buetow.org/<name>[/...] request to this CGI through
# slowcgi, chrooted to /var/www. Only shell builtins are used: the chroot
# holds a copy of the static /bin/sh (OpenBSD ksh) and nothing else, so
# output goes through ksh's print builtin (printf is /usr/bin/printf).
#
#   ?go-get=1  -> 200 page whose go-import/go-source meta tags map
#                 git.buetow.org/<name> to https://github.com/snonux/<name>
#                 (the go command needs this page; a redirect to the forge
#                 would announce github.com/snonux/<name> and fail the
#                 prefix check)
#   otherwise  -> 302 to https://github.com/snonux/<name>
#
# No list of projects: any well-formed <name> maps to the same name on the
# forge. Moving the forge means changing FORGE below.

FORGE=https://github.com/snonux
HOST=git.buetow.org

# DOCUMENT_URI is the decoded path without the query string.
path=${DOCUMENT_URI#/}
name=${path%%/*}

# Repository names only: no empty name, no leading dot, nothing outside
# [A-Za-z0-9._-], so the name is safe to print into HTML and headers and
# holds no backslash for print to interpret.
case $name in
'' | .* | *[!A-Za-z0-9._-]*)
	print -n 'Status: 404 Not Found\r\nContent-Type: text/plain\r\n\r\nnot found\n'
	exit 0
	;;
esac

module=$HOST/$name
repo=$FORGE/$name

case "&$QUERY_STRING&" in
*'&go-get=1&'*)
	print -n 'Content-Type: text/html; charset=utf-8\r\n\r\n'
	print '<!DOCTYPE html>\n<html>\n<head>'
	print "<meta name=\"go-import\" content=\"$module git $repo\">"
	print "<meta name=\"go-source\" content=\"$module $repo $repo/tree/HEAD{/dir} $repo/blob/HEAD{/dir}/{file}#L{line}\">"
	print "<title>$module</title>\n</head>\n<body>"
	print "<p>Go module <code>$module</code> lives at <a href=\"$repo\">$repo</a>.</p>"
	print '</body>\n</html>'
	;;
*)
	print -n "Status: 302 Found\r\nLocation: $repo\r\nContent-Type: text/plain\r\n\r\n$repo\n"
	;;
esac
