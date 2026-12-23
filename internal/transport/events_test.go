package transport

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

// The kinds are read from the source: whatever addEvent writes must have a Ukrainian label, or the order desk shows
// the raw code in «зміни диспетчера».
func TestEveryEventKindHasALabel(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, f := range pkgs["transport"].Files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "addEvent" {
				return true
			}
			// addEvent(ctx, tx, id, now, userID, userName, kind, status, note)
			lit, ok := call.Args[6].(*ast.BasicLit)
			if !ok {
				t.Errorf("%s: write the kind as a string literal, so this test can read it", fset.Position(call.Pos()))
				return true
			}
			k, _ := strconv.Unquote(lit.Value)
			kinds[k] = true
			return true
		})
	}
	if len(kinds) < 9 {
		t.Fatalf("found only %v", kinds)
	}
	for k := range kinds {
		if eventLabels[k] == "" {
			t.Errorf("event kind %q has no label", k)
		}
	}
}

func TestEventLabel(t *testing.T) {
	for _, c := range []struct {
		e    Event
		want string
	}{
		{Event{Kind: "status", Status: Accepted}, "Прийнято"},
		{Event{Kind: "status", Status: "?"}, "змінено статус"},
		{Event{Kind: "assignment"}, "змінено призначення"},
		{Event{Kind: "a kind of a newer version"}, "змінено замовлення"},
	} {
		if got := eventLabel(c.e); got != c.want {
			t.Errorf("%+v: %q, want %q", c.e, got, c.want)
		}
	}
}
