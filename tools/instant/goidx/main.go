// Command goidx indexes Go source for the Instant impact tools (docs/ci/INSTANT.md).
//
// It parses files with go/parser (no type checking, so it is fast and never needs the build to work) and prints one JSON
// document: for every file its package clause, imports, build constraint, embed patterns and every top-level declaration with
// a comment-free content hash and the names it refers to. The Node side compares two indexes (base and head) and walks the
// reference graph; the reference sets are deliberately over-approximate (name based), because a missed edge is a missed test.
//
//	goidx [-root DIR] [-only a,b] [-src name=path ...]  files...
//
// With no file arguments it walks DIR (default ".") for *.go files, skipping vendor, node_modules, testdata and dot folders.
// "-src label=path" indexes the content of path but reports it under label (used to index a file as it was at the base commit).
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Decl is one top-level declaration (a func, a method, a type, or one name of a var or const spec).
type Decl struct {
	Kind   string   `json:"kind"`             // func, method, type, var, const
	Name   string   `json:"name"`             // identifier
	Recv   string   `json:"recv,omitempty"`   // receiver type name for methods
	Key    string   `json:"key"`              // Name, or Recv.Name for methods
	Hash   string   `json:"hash"`             // sha256 (first 12 bytes) of the comment-free printed declaration
	Line   int      `json:"line"`             // first line
	End    int      `json:"end,omitempty"`    // last line
	Routes []Route  `json:"routes,omitempty"` // route registrations made inside this declaration
	Q      []string `json:"q,omitempty"`      // "importpath.Name" references through an import alias
	U      []string `json:"u,omitempty"`      // identifiers used without a qualifier
	S      []string `json:"s,omitempty"`      // names used as x.Name where x is not an import alias (methods, fields)
	Str    []string `json:"str,omitempty"`    // string literals that look like routes or paths
	Fields []string `json:"fields,omitempty"` // struct field names (types only), interface method names
	Test   string   `json:"test,omitempty"`   // Test, Benchmark, Example or Fuzz for test entry points
	Effect bool     `json:"effect,omitempty"` // runs at load time: init(), or a var whose initializer calls something
	Ptr    bool     `json:"ptr,omitempty"`    // method with a pointer receiver (a change moves the type's method set)
	Sig    string   `json:"sig,omitempty"`    // hash of the name, receiver and signature of a func or method: a change breaks callers at compile time
}

// Route is a call like mux.HandleFunc("GET /api/x", s.handleX): the pattern and the names the other arguments refer to.
type Route struct {
	Pattern string   `json:"pattern"`
	Refs    []string `json:"refs"`
}

// File is one indexed file.
type File struct {
	Path        string            `json:"path"`
	Pkg         string            `json:"pkg"`
	Imports     map[string]string `json:"imports"` // alias -> import path
	ImpHash     string            `json:"impHash"` // hash of the sorted import list
	Build       string            `json:"build,omitempty"`
	Pragmas     string            `json:"pragmas,omitempty"`     // hash of every //go: and //export directive and the cgo preamble
	EffectOrder string            `json:"effectOrder,omitempty"` // hash of the load-time declarations in source order (init order is behaviour)
	Embeds      []string          `json:"embeds,omitempty"`
	Special     []string          `json:"special,omitempty"` // cgo, linkname, dotimport, reflect-dispatch
	Blanks      []string          `json:"blanks,omitempty"`  // blank imports (import _ "x"): an edge in the package graph that has no alias
	Decls       []Decl            `json:"decls"`
	TestMain    bool              `json:"testMain,omitempty"`
	Error       string            `json:"error,omitempty"`
}

// keepStr: extra string literals to retain in Str (feature names such as MCP tool names), from -keep.
var keepStr = map[string]struct{}{}

var routeLike = regexp.MustCompile(`^(/|(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS) /)`)

// pkgNames maps an import path to its real package name (-names file); only the module's own packages matter.
var pkgNames = map[string]string{}

func hashOf(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:12]) }

func uniqSorted(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.ParenExpr:
		return recvName(t.X)
	}
	return ""
}

type refs struct{ q, u, s, str map[string]struct{} }

func newRefs() *refs {
	return &refs{map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}}
}

// locals returns every identifier a node declares inside itself (parameters, results, receivers, :=, var, range, type switch).
// An import alias that is also declared locally may be shadowed, so a selector on it is recorded both ways.
func locals(n ast.Node) map[string]struct{} {
	l := map[string]struct{}{}
	add := func(id *ast.Ident) {
		if id != nil {
			l[id.Name] = struct{}{}
		}
	}
	fields := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, f := range fl.List {
			for _, id := range f.Names {
				add(id)
			}
		}
	}
	ast.Inspect(n, func(x ast.Node) bool {
		switch t := x.(type) {
		case *ast.FuncDecl:
			fields(t.Recv)
		case *ast.FuncType:
			fields(t.Params)
			fields(t.Results)
		case *ast.AssignStmt:
			if t.Tok == token.DEFINE {
				for _, e := range t.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						add(id)
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range t.Names {
				add(id)
			}
		case *ast.RangeStmt:
			if t.Tok == token.DEFINE {
				if id, ok := t.Key.(*ast.Ident); ok {
					add(id)
				}
				if id, ok := t.Value.(*ast.Ident); ok {
					add(id)
				}
			}
		case *ast.TypeSwitchStmt:
			if as, ok := t.Assign.(*ast.AssignStmt); ok {
				for _, e := range as.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						add(id)
					}
				}
			}
		}
		return true
	})
	return l
}

// httpVerbs: a bare verb literal next to a request is the evidence of WHICH route a test calls (httptest.NewRequest("POST", url, ...)).
var httpVerbs = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}

func collect(n ast.Node, imports map[string]string, r *refs) {
	shadow := locals(n)
	ast.Inspect(n, func(x ast.Node) bool {
		switch t := x.(type) {
		case *ast.SelectorExpr:
			if id, ok := t.X.(*ast.Ident); ok {
				if p, ok := imports[id.Name]; ok {
					r.q[p+"."+t.Sel.Name] = struct{}{}
					if _, sh := shadow[id.Name]; !sh {
						return false
					}
					r.s[t.Sel.Name] = struct{}{} // may be a local variable named like the import: also a method or field name
					return false
				}
			}
			r.s[t.Sel.Name] = struct{}{}
			collect(t.X, imports, r)
			return false
		case *ast.Ident:
			r.u[t.Name] = struct{}{}
		case *ast.BasicLit:
			if t.Kind == token.STRING {
				if s, err := strconv.Unquote(t.Value); err == nil && len(s) <= 200 {
					if _, keep := keepStr[s]; keep || routeLike.MatchString(s) || httpVerbs[s] {
						r.str[s] = struct{}{}
					}
				}
			}
		}
		return true
	})
}

// routesIn finds registration calls whose first argument is a route pattern.
func routesIn(n ast.Node, imports map[string]string) []Route {
	var out []Route
	refsOf := func(nodes ...ast.Node) []string {
		r := newRefs()
		for _, a := range nodes {
			collect(a, imports, r)
		}
		refs := map[string]struct{}{}
		for _, m := range []map[string]struct{}{r.u, r.s, r.q} {
			for k := range m {
				refs[k] = struct{}{}
			}
		}
		return uniqSorted(refs)
	}
	ast.Inspect(n, func(x ast.Node) bool {
		// table form: {pattern: "/api/x", methods: map[string]routeFunc{http.MethodGet: func(...) { h.get(...) }}}
		if cl, ok := x.(*ast.CompositeLit); ok {
			var pat string
			var methods *ast.CompositeLit
			var helper ast.Expr // methods: get(handler) or another helper call
			for _, e := range cl.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				k, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				switch k.Name {
				case "pattern":
					if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil && routeLike.MatchString(s) {
							pat = s
						}
					}
				case "methods":
					if m, ok := kv.Value.(*ast.CompositeLit); ok {
						methods = m
					} else {
						helper = kv.Value
					}
				}
			}
			if pat != "" {
				if methods == nil && helper != nil {
					verb := ""
					if c, ok := helper.(*ast.CallExpr); ok {
						if id, ok := c.Fun.(*ast.Ident); ok {
							switch strings.ToLower(id.Name) {
							case "get", "post", "put", "patch", "delete", "head":
								verb = strings.ToUpper(id.Name)
							}
						}
					}
					out = append(out, Route{Pattern: strings.TrimSpace(verb + " " + pat), Refs: refsOf(helper)})
				} else if methods == nil {
					out = append(out, Route{Pattern: pat, Refs: refsOf(cl)})
				} else {
					for _, e := range methods.Elts {
						kv, ok := e.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						verb := ""
						switch k := kv.Key.(type) {
						case *ast.SelectorExpr:
							verb = strings.ToUpper(strings.TrimPrefix(k.Sel.Name, "Method"))
						case *ast.BasicLit:
							verb, _ = strconv.Unquote(k.Value)
						}
						out = append(out, Route{Pattern: strings.TrimSpace(verb + " " + pat), Refs: refsOf(kv.Value)})
					}
				}
			}
			return true
		}
		c, ok := x.(*ast.CallExpr)
		if !ok || len(c.Args) < 2 {
			return true
		}
		lit, ok := c.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		pat, err := strconv.Unquote(lit.Value)
		if err != nil || !routeLike.MatchString(pat) {
			return true
		}
		// helper-call form: bbRoute("/api/x", match, bbM(http.MethodGet, func...)) or srvRoute("/api/x", match, map[string]routeFunc{http.MethodGet: ...})
		verbOf := func(e ast.Expr) string {
			if s, ok := e.(*ast.SelectorExpr); ok && strings.HasPrefix(s.Sel.Name, "Method") {
				return strings.ToUpper(strings.TrimPrefix(s.Sel.Name, "Method"))
			}
			return ""
		}
		emitted := false
		for _, a := range c.Args[1:] {
			if m, ok := a.(*ast.CompositeLit); ok {
				for _, e := range m.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if v := verbOf(kv.Key); v != "" {
							out = append(out, Route{Pattern: v + " " + pat, Refs: refsOf(kv.Value)})
							emitted = true
						}
					}
				}
				continue
			}
			var verbs []string
			ast.Inspect(a, func(y ast.Node) bool {
				if s, ok := y.(*ast.SelectorExpr); ok {
					if v := verbOf(s); v != "" {
						verbs = append(verbs, v)
					}
				}
				return true
			})
			for _, v := range verbs {
				out = append(out, Route{Pattern: v + " " + pat, Refs: refsOf(a)})
				emitted = true
			}
		}
		if !emitted {
			out = append(out, Route{Pattern: pat, Refs: refsOf(exprNodes(c.Args[1:])...)})
		}
		return true
	})
	return out
}

func exprNodes(es []ast.Expr) []ast.Node {
	out := make([]ast.Node, len(es))
	for i, e := range es {
		out[i] = e
	}
	return out
}

func printNode(fset *token.FileSet, n ast.Node) []byte {
	var b bytes.Buffer
	_ = (&printer.Config{Mode: printer.RawFormat, Tabwidth: 4}).Fprint(&b, fset, n)
	return b.Bytes()
}

func hasCall(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if _, ok := x.(*ast.CallExpr); ok {
			found = true
		}
		if _, ok := x.(*ast.FuncLit); ok {
			return false // a closure body does not run at load time
		}
		return !found
	})
	return found
}

func hasIota(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && id.Name == "iota" {
			found = true
		}
		return !found
	})
	return found
}

func testKind(name string, isTestFile bool, fn *ast.FuncDecl) string {
	if !isTestFile || fn.Recv != nil {
		return ""
	}
	for _, p := range []string{"Test", "Benchmark", "Example", "Fuzz"} {
		if strings.HasPrefix(name, p) {
			rest := name[len(p):]
			if rest == "" || rest[0] < 'a' || rest[0] > 'z' {
				return p
			}
		}
	}
	return ""
}

var goosList = map[string]bool{"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true, "hurd": true, "illumos": true, "ios": true, "js": true, "linux": true, "nacl": true, "netbsd": true, "openbsd": true, "plan9": true, "solaris": true, "wasip1": true, "windows": true, "zos": true}
var goarchList = map[string]bool{"386": true, "amd64": true, "amd64p32": true, "arm": true, "armbe": true, "arm64": true, "arm64be": true, "loong64": true, "mips": true, "mipsle": true, "mips64": true, "mips64le": true, "mips64p32": true, "mips64p32le": true, "ppc": true, "ppc64": true, "ppc64le": true, "riscv": true, "riscv64": true, "s390": true, "s390x": true, "sparc": true, "sparc64": true, "wasm": true}

// fileTag is the implicit build constraint a file name carries (x_windows.go, x_linux_arm64_test.go): renaming a file changes which builds see it.
func fileTag(label string) string {
	name := strings.TrimSuffix(filepath.Base(label), ".go")
	name = strings.TrimSuffix(name, "_test")
	parts := strings.Split(name, "_")
	n := len(parts)
	if n >= 3 && goosList[parts[n-2]] && goarchList[parts[n-1]] {
		return parts[n-2] + "_" + parts[n-1]
	}
	if n >= 2 && (goosList[parts[n-1]] || goarchList[parts[n-1]]) {
		return parts[n-1]
	}
	return ""
}

// pragmaHash covers what a declaration hash cannot: compiler directives (//go:linkname, //go:embed, //go:build, //export, //go:noinline ...)
// with their exact text, and the cgo preamble above import "C". Moving a directive or retargeting it changes the hash.
func pragmaHash(af *ast.File) string {
	var parts []string
	isPragma := func(t string) bool {
		return strings.HasPrefix(t, "//go:") || strings.HasPrefix(t, "//export ") || strings.HasPrefix(t, "// +build")
	}
	for _, cg := range af.Comments {
		for _, c := range cg.List {
			if isPragma(c.Text) {
				parts = append(parts, "text|"+c.Text) // text only: a line number would change on every edit above it
			}
		}
	}
	// the owner matters too: moving //go:embed from one var to the next changes what is embedded where
	owned := func(owner string, cg *ast.CommentGroup) {
		if cg == nil {
			return
		}
		for _, c := range cg.List {
			if isPragma(c.Text) {
				parts = append(parts, "owner|"+owner+"|"+c.Text)
			}
		}
	}
	for _, d := range af.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			owned(d.Name.Name, d.Doc)
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				for _, sp := range d.Specs {
					if is, ok := sp.(*ast.ImportSpec); ok {
						if p, _ := strconv.Unquote(is.Path.Value); p == "C" {
							for _, g := range []*ast.CommentGroup{d.Doc, is.Doc} {
								if g != nil {
									parts = append(parts, "cgo|"+g.Text())
								}
							}
						}
					}
				}
				continue
			}
			first := ""
			if len(d.Specs) > 0 {
				switch sp := d.Specs[0].(type) {
				case *ast.ValueSpec:
					if len(sp.Names) > 0 {
						first = sp.Names[0].Name
					}
				case *ast.TypeSpec:
					first = sp.Name.Name
				}
			}
			owned(first, d.Doc)
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.ValueSpec:
					owner := ""
					if len(sp.Names) > 0 {
						owner = sp.Names[0].Name
					}
					owned(owner, sp.Doc)
				case *ast.TypeSpec:
					owned(sp.Name.Name, sp.Doc)
				}
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	return hashOf([]byte(strings.Join(parts, "\n")))
}

func indexFile(label, path string) File {
	f := File{Path: filepath.ToSlash(label), Imports: map[string]string{}, Decls: []Decl{}}
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		// ParseFile returns a partial tree for a syntax error: that is still an unparseable file, never a quietly smaller one.
		f.Error = err.Error()
		return f
	}
	f.Pkg = af.Name.Name
	isTest := strings.HasSuffix(label, "_test.go")
	var imps []string
	for _, im := range af.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		imps = append(imps, p)
		name := filepath.Base(p)
		// "v2" style suffixes: the package name is the previous element.
		if m := regexp.MustCompile(`^v[0-9]+$`).MatchString(name); m {
			name = filepath.Base(filepath.Dir(p))
		}
		name = strings.TrimPrefix(name, "go-")
		if real, ok := pkgNames[p]; ok { // the module's own packages: the real package clause, from go list
			name = real
		}
		if im.Name != nil {
			name = im.Name.Name
		}
		switch name {
		case "_":
			f.Blanks = append(f.Blanks, p)
			continue
		case ".":
			f.Special = append(f.Special, "dotimport:"+p)
			continue
		}
		f.Imports[name] = p
		if p == "C" {
			f.Special = append(f.Special, "cgo")
		}
		if p == "unsafe" || p == "reflect" {
			// reflect-based dispatch cannot be followed by name
			f.Special = append(f.Special, "imports:"+p)
		}
	}
	sort.Strings(imps)
	f.ImpHash = hashOf([]byte(strings.Join(imps, "\n")))
	for _, cg := range af.Comments {
		for _, c := range cg.List {
			t := c.Text
			switch {
			case strings.HasPrefix(t, "//go:build "):
				f.Build = strings.TrimSpace(strings.TrimPrefix(t, "//go:build "))
			case strings.HasPrefix(t, "//go:embed "):
				f.Embeds = append(f.Embeds, strings.TrimSpace(strings.TrimPrefix(t, "//go:embed ")))
			case strings.HasPrefix(t, "//go:linkname"):
				f.Special = append(f.Special, "linkname")
			case strings.HasPrefix(t, "// +build"):
				f.Build += " " + t
			}
		}
	}
	sort.Strings(f.Embeds)
	f.Pragmas = pragmaHash(af)
	if tag := fileTag(label); tag != "" {
		f.Build = strings.TrimSpace(f.Build + " filetag:" + tag)
	}

	// Doc and trailing comments are not part of a declaration's meaning: drop them so a comment edit leaves the hash alone.
	ast.Inspect(af, func(x ast.Node) bool {
		switch t := x.(type) {
		case *ast.FuncDecl:
			t.Doc = nil
		case *ast.GenDecl:
			t.Doc = nil
		case *ast.TypeSpec:
			t.Doc, t.Comment = nil, nil
		case *ast.ValueSpec:
			t.Doc, t.Comment = nil, nil
		case *ast.Field:
			t.Doc, t.Comment = nil, nil
		}
		return true
	})

	for _, d := range af.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			r := newRefs()
			collect(d, f.Imports, r)
			dc := Decl{Kind: "func", Name: d.Name.Name, Key: d.Name.Name, Line: fset.Position(d.Pos()).Line}
			if d.Recv != nil && len(d.Recv.List) > 0 {
				dc.Kind = "method"
				dc.Recv = recvName(d.Recv.List[0].Type)
				_, dc.Ptr = d.Recv.List[0].Type.(*ast.StarExpr)
				dc.Key = dc.Recv + "." + dc.Name
			}
			if dc.Kind == "func" && (dc.Name == "init" || dc.Name == "main") {
				dc.Effect = dc.Name == "init"
			}
			dc.Test = testKind(dc.Name, isTest, d)
			if isTest && dc.Name == "TestMain" && dc.Kind == "func" {
				f.TestMain = true
			}
			dc.Hash = hashOf(printNode(fset, d))
			sigSrc := append([]byte(d.Name.Name+"|"), printNode(fset, d.Type)...)
			if d.Recv != nil {
				sigSrc = append(sigSrc, printNode(fset, d.Recv)...)
			}
			dc.Sig = hashOf(sigSrc)
			dc.End = fset.Position(d.End()).Line
			dc.Routes = routesIn(d, f.Imports)
			dc.Q, dc.U, dc.S, dc.Str = uniqSorted(r.q), uniqSorted(r.u), uniqSorted(r.s), uniqSorted(r.str)
			f.Decls = append(f.Decls, dc)
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			blockIota := d.Tok == token.CONST && hasIota(d)
			blockHash := ""
			lastExplicit := "" // an implicit repetition (a const with no value) means whatever the previous spec said
			if blockIota {
				blockHash = hashOf(printNode(fset, d))
			}
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					r := newRefs()
					collect(sp, f.Imports, r)
					dc := Decl{Kind: "type", Name: sp.Name.Name, Key: sp.Name.Name, Line: fset.Position(sp.Pos()).Line, End: fset.Position(sp.End()).Line}
					dc.Hash = hashOf(printNode(fset, sp))
					fields := map[string]struct{}{}
					ast.Inspect(sp.Type, func(x ast.Node) bool {
						switch t := x.(type) {
						case *ast.Field:
							for _, n := range t.Names {
								fields[n.Name] = struct{}{}
							}
							if len(t.Names) == 0 { // embedded type: promotes its names
								if n := recvName(t.Type); n != "" {
									fields[n] = struct{}{}
								}
							}
						}
						return true
					})
					dc.Fields = uniqSorted(fields)
					dc.Q, dc.U, dc.S, dc.Str = uniqSorted(r.q), uniqSorted(r.u), uniqSorted(r.s), uniqSorted(r.str)
					f.Decls = append(f.Decls, dc)
				case *ast.ValueSpec:
					r := newRefs()
					collect(sp, f.Imports, r)
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					h := hashOf(printNode(fset, sp))
					if d.Tok == token.CONST && !blockIota {
						if len(sp.Values) == 0 && sp.Type == nil {
							h = hashOf(append(printNode(fset, sp), lastExplicit...))
						} else {
							lastExplicit = string(printNode(fset, sp))
						}
					}
					if blockIota {
						h = blockHash
					}
					effect := kind == "var" && len(sp.Values) > 0 && hasCall(sp)
					for _, n := range sp.Names {
						if n.Name == "_" {
							// a blank var runs its initializer for effect only
							dc := Decl{Kind: kind, Name: "_", Key: "_" + h[:8], Hash: h, Line: fset.Position(sp.Pos()).Line, Effect: effect || kind == "var"}
							dc.Q, dc.U, dc.S, dc.Str = uniqSorted(r.q), uniqSorted(r.u), uniqSorted(r.s), uniqSorted(r.str)
							f.Decls = append(f.Decls, dc)
							continue
						}
						dc := Decl{Kind: kind, Name: n.Name, Key: n.Name, Hash: h, Line: fset.Position(sp.Pos()).Line, End: fset.Position(sp.End()).Line, Effect: effect}
						dc.Routes = routesIn(sp, f.Imports)
						dc.Q, dc.U, dc.S, dc.Str = uniqSorted(r.q), uniqSorted(r.u), uniqSorted(r.s), uniqSorted(r.str)
						f.Decls = append(f.Decls, dc)
					}
				}
			}
		}
	}
	// Two declarations with one key (several init functions, blank vars) must not collapse into one: number the later ones in source order.
	seen := map[string]int{}
	var eff []string
	for i := range f.Decls {
		d := &f.Decls[i]
		if n := seen[d.Key]; n > 0 {
			d.Key = fmt.Sprintf("%s#%d", d.Key, n)
		}
		seen[f.Decls[i].Key]++
		if d.Effect {
			eff = append(eff, d.Hash)
		}
	}
	if len(eff) > 0 {
		f.EffectOrder = hashOf([]byte(strings.Join(eff, "\n")))
	}
	sort.SliceStable(f.Decls, func(i, j int) bool { return f.Decls[i].Key < f.Decls[j].Key })
	sort.Strings(f.Special)
	return f
}

type srcFlag []string

func (s *srcFlag) String() string     { return strings.Join(*s, ",") }
func (s *srcFlag) Set(v string) error { *s = append(*s, v); return nil }

func main() {
	root := flag.String("root", ".", "directory to walk when no files are given")
	var srcs srcFlag
	flag.Var(&srcs, "src", "label=path: index path's content under label")
	list := flag.String("list", "", "file with one label=path per line (avoids the command-line length limit)")
	keep := flag.String("keep", "", "JSON array of extra string literals to keep in each declaration's str list")
	names := flag.String("names", "", "JSON file {importPath: packageName} for the module's own packages")
	flag.Parse()
	if *keep != "" {
		if b, err := os.ReadFile(*keep); err == nil {
			var list []string
			if json.Unmarshal(b, &list) == nil {
				for _, k := range list {
					keepStr[k] = struct{}{}
				}
			}
		}
	}
	if *names != "" {
		b, err := os.ReadFile(*names)
		if err == nil {
			_ = json.Unmarshal(b, &pkgNames)
		}
	}

	type job struct{ label, path string }
	var jobs []job
	for _, s := range srcs {
		i := strings.Index(s, "=")
		if i < 0 {
			fmt.Fprintln(os.Stderr, "bad -src", s)
			os.Exit(2)
		}
		jobs = append(jobs, job{s[:i], s[i+1:]})
	}
	if *list != "" {
		b, err := os.ReadFile(*list)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimRight(line, "\r")
			if i := strings.Index(line, "="); i > 0 {
				jobs = append(jobs, job{line[:i], line[i+1:]})
			}
		}
	}
	for _, a := range flag.Args() {
		jobs = append(jobs, job{a, a})
	}
	if len(jobs) == 0 {
		_ = filepath.WalkDir(*root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil //nolint:nilerr // an unreadable entry is skipped on purpose; the index only lists what it can read
			}
			name := d.Name()
			if d.IsDir() {
				if p != *root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "testdata" || name == "dist") {
					return fs.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(name, ".go") {
				rel, _ := filepath.Rel(*root, p)
				jobs = append(jobs, job{rel, p})
			}
			return nil
		})
	}
	out := make([]File, len(jobs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, j job) {
			defer wg.Done()
			out[i] = indexFile(j.label, j.path)
			<-sem
		}(i, j)
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
