package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"legkyi/internal/registry"
)

// Every action written to the audit log must be offered by the log's filter. The calls are read from the source:
// the action is a literal argument, or a variable whose assigned literals are taken from
// the enclosing function.
func TestEveryAuditActionIsDeclared(t *testing.T) {
	declared := map[string]bool{}
	for _, a := range registry.Installed().AuditActions() {
		declared[a] = true
	}
	// position of the action among the arguments, by the called function
	position := map[string]int{"auditBy": 2, "auditTx": 3, "audit": 4, "sendBackupFile": 4}
	found := 0
	check := func(where token.Position, e ast.Expr) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return
		}
		found++
		if s, _ := strconv.Unquote(lit.Value); !declared[s] {
			t.Errorf("%s: «%s» is not in any module's AuditActions", where, s)
		}
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				at, ok := position[sel.Sel.Name]
				if sel.Sel.Name == "Audit" { // core.Services.Audit(tx, ip, who, action, detail) or platform.Audit(tx, now, ip, login, role, action, detail)
					at, ok = len(call.Args)-2, true
				}
				if !ok || at < 0 || at >= len(call.Args) {
					return true
				}
				arg := call.Args[at]
				check(fset.Position(arg.Pos()), arg)
				name, ok := arg.(*ast.Ident)
				if !ok {
					return true
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					as, ok := n.(*ast.AssignStmt)
					if !ok || len(as.Lhs) != len(as.Rhs) {
						return true
					}
					for i, l := range as.Lhs {
						if id, ok := l.(*ast.Ident); ok && id.Name == name.Name {
							check(fset.Position(as.Pos()), as.Rhs[i])
						}
					}
					return true
				})
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 50 {
		t.Fatalf("only %d audit calls recognised: the scan no longer matches the code", found)
	}
}
