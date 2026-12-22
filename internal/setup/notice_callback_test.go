package setup

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// BL-623: closeThreadWindows must not make a syscall.NewCallback per call. The Windows runtime keeps at most 2000 callbacks and
// never frees one, so a callback made per call with captured state would run out. This reads notice_windows.go, so it runs on
// every OS; the Windows-only smoke check in notice_callback_windows_test.go calls the real function.
func TestBL623CloseThreadWindowsMakesNoCallbackPerCall(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "notice_windows.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	isNewCallback := func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		return ok && (sel.Sel.Name == "NewCallback" || sel.Sel.Name == "NewCallbackCDecl")
	}
	var found, atPackageLevel bool
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name != "closeThreadWindows" {
				continue
			}
			found = true
			ast.Inspect(d, func(n ast.Node) bool {
				if isNewCallback(n) {
					t.Errorf("%s: closeThreadWindows makes a new callback on every call; make it once at package level",
						fset.Position(n.Pos()))
				}
				return true
			})
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				ast.Inspect(d, func(n ast.Node) bool {
					if isNewCallback(n) {
						atPackageLevel = true
					}
					return true
				})
			}
		}
	}
	if !found {
		t.Fatal("closeThreadWindows not found in notice_windows.go")
	}
	if !atPackageLevel {
		t.Error("no package-level callback made with syscall.NewCallback in notice_windows.go")
	}
}
