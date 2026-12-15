package outbound

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// forbidden lists, per package, what opens a connection to somewhere without the guard. Outside this
// package nothing may use them: a request to an address somebody chose goes through Client.
var forbidden = map[string][]string{
	"net/http": {"DefaultClient", "DefaultTransport", "Client", "Transport", "Get", "Head", "Post", "PostForm", "ProxyFromEnvironment"},
	"net": {"Dial", "DialTimeout", "DialTCP", "DialUDP", "DialIP", "DialUnix", "Dialer", "Resolver", "DefaultResolver",
		"LookupHost", "LookupIP", "LookupAddr", "LookupCNAME", "LookupMX", "LookupNS", "LookupSRV", "LookupTXT", "LookupPort"},
	"crypto/tls":        {"Dial", "DialWithDialer", "Dialer"},
	"net/http/httputil": {"ReverseProxy", "NewSingleHostReverseProxy"},
	"net/smtp":          {"Dial", "SendMail"},
	"net/rpc":           {"Dial", "DialHTTP", "DialHTTPPath"},
}

// violations returns where a file uses something forbidden.
func violations(fset *token.FileSet, file *ast.File) []string {
	names := map[string]string{} // local name -> import path
	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if _, watched := forbidden[path]; !watched {
			continue
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		names[name] = path
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil && slices.Contains(forbidden[names[id.Name]], sel.Sel.Name) {
			found = append(found, fset.Position(sel.Pos()).String()+": "+names[id.Name]+"."+sel.Sel.Name)
		}
		return true
	})
	return found
}

func parse(t *testing.T, name, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return violations(fset, file)
}

// The rule finds what it is meant to find, however the package is imported.
func TestTheRuleFindsUnguardedConnections(t *testing.T) {
	bad := map[string]string{
		"client":    `package p; import "net/http"; var c = &http.Client{}`,
		"default":   `package p; import "net/http"; func f() { _ = http.DefaultClient }`,
		"get":       `package p; import "net/http"; func f() { _, _ = http.Get("x") }`,
		"transport": `package p; import "net/http"; var t = http.Transport{}`,
		"alias":     `package p; import h "net/http"; func f() { _, _ = h.Post("x", "", nil) }`,
		"dial":      `package p; import "net"; func f() { _, _ = net.Dial("tcp", "x") }`,
		"dialer":    `package p; import "net"; var d net.Dialer`,
		"lookup":    `package p; import "net"; func f() { _, _ = net.LookupHost("x") }`,
		"tls":       `package p; import "crypto/tls"; func f() { _, _ = tls.Dial("tcp", "x", nil) }`,
		"proxy":     `package p; import "net/http/httputil"; func f() { _ = httputil.NewSingleHostReverseProxy(nil) }`,
		"smtp":      `package p; import "net/smtp"; func f() { _ = smtp.SendMail("", nil, "", nil, nil) }`,
		"field":     `package p; import "net/http"; type t struct{ c http.Client }`,
	}
	for name, src := range bad {
		if len(parse(t, name+".go", src)) == 0 {
			t.Errorf("%s: not found in %s", name, src)
		}
	}
	good := map[string]string{
		"server":    `package p; import "net/http"; func f(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 400); _ = http.StatusOK }`,
		"listen":    `package p; import "net"; func f() { _, _ = net.Listen("tcp", ":0"); _ = net.ParseIP("1.1.1.1") }`,
		"shadowed":  `package p; func f(http struct{ Get int }) { _ = http.Get }`,
		"unrelated": `package p; import "fmt"; type c struct{ Client int }; func f(x c) { fmt.Println(x.Client) }`,
	}
	for name, src := range good {
		if got := parse(t, name+".go", src); len(got) != 0 {
			t.Errorf("%s: wrongly found %v", name, got)
		}
	}
}

// ADR 0077: every outgoing request of the product goes through this package. A new importer, MCP
// client or AI provider that opens its own connection fails here, whatever its author meant.
func TestNoUnguardedOutgoingRequests(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("the module root is not where this test expects it: %v", err)
	}
	skipped := map[string]bool{"node_modules": true, ".git": true, ".claude": true, "bin": true, "outbound": true, "testdata": true, "harness": true}
	var found []string
	var files int
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && skipped[d.Name()]:
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		files++
		found = append(found, violations(fset, file)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 50 {
		t.Fatalf("read %d files: the walk does not cover the module", files)
	}
	for _, f := range found {
		t.Errorf("%s: an outgoing connection that does not go through core/outbound (ADR 0077)", strings.TrimPrefix(f, root+"/"))
	}
}
