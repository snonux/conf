package frontends

import (
	"fmt"
	"html"

	. "github.com/snonux/gonf/api"
)

// goVanityHost serves the host-neutral Go import paths git.buetow.org/<name>,
// so a module path no longer names the forge that happens to host it.
const goVanityHost = "git.buetow.org"

// goVanityRoot is the httpd document root (outside the chroot view) of the
// per-module pages; httpd.conf.tmpl rewrites /<name>/... to <name>/index.html.
const goVanityRoot = "/var/www/htdocs/" + goVanityHost

// goVanityForge is where the repositories really live. Moving them means
// changing this line (and redeploying), not every module's import paths.
const goVanityForge = "https://github.com/snonux"

// goModules are the repositories whose Go module path is
// git.buetow.org/<name>. Add a name here before switching a repository's
// go.mod to the vanity path: the go command looks the page up first.
// github.com/mimecast/dtail deliberately keeps its own path.
var goModules = []string{
	"hexai",
}

// goImportPage renders the page `go` fetches for git.buetow.org/<name>/...
// with ?go-get=1. A plain 302 to the forge would not work: the go command
// requires the go-import prefix to match the requested import path, and the
// forge's own page announces github.com/snonux/<name> instead. go-source
// gives pkg.go.dev its source links. httpd cannot branch on the query
// string, so browsers get the same page and follow the meta refresh.
func goImportPage(name string) string {
	module := goVanityHost + "/" + name
	repo := goVanityForge + "/" + name
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="go-import" content="%[1]s git %[2]s">
<meta name="go-source" content="%[1]s %[2]s %[2]s/tree/HEAD{/dir} %[2]s/blob/HEAD{/dir}/{file}#L{line}">
<meta http-equiv="refresh" content="0; url=%[2]s">
<title>%[1]s</title>
</head>
<body>
<p>Go module <code>%[1]s</code> lives at <a href="%[2]s">%[2]s</a>.</p>
</body>
</html>
`, html.EscapeString(module), html.EscapeString(repo))
}

// goVanityPages declares the document root and one index.html per entry of
// goModules. A page apply after its Dir without DependsOn (gonf orders a path
// after its parent). Pages of names removed from goModules are left behind;
// delete them by hand (they only keep resolving the old name).
func goVanityPages() {
	Dir(goVanityRoot, RootOwned)
	for _, name := range goModules {
		Dir(goVanityRoot+"/"+name, RootOwned)
		File(goVanityRoot+"/"+name+"/index.html", WithContent(goImportPage(name)), RootOwned)
	}
}
