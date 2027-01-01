package store_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type debtWriter struct {
	looksIn string
	why     string
}

var debtWriters = map[string]debtWriter{
	"(*pgUndoTx).Write":                           {looksIn: "(*PostgresSettlementLedger).inUndoTx"},
	"(*PostgresCorrections).CreateAdjustment":     {looksIn: "(*PostgresCorrections).CreateAdjustment"},
	"(*PostgresWalletRepository).returnPayout":    {looksIn: "(*PostgresWalletRepository).returnPayout"},
	"(*PostgresWalletRepository).RequestPayoutTx": {why: "takes at most the withdrawable money"},
	"(*PostgresLedgerRepository).ChargeFee":       {why: "takes at most the balance"},
}

func funcName(f *ast.FuncDecl) string {
	if f.Recv == nil {
		return f.Name.Name
	}
	recv := f.Recv.List[0].Type
	if star, ok := recv.(*ast.StarExpr); ok {
		if id, ok := star.X.(*ast.Ident); ok {
			return "(*" + id.Name + ")." + f.Name.Name
		}
	}
	if id, ok := recv.(*ast.Ident); ok {
		return id.Name + "." + f.Name.Name
	}
	return f.Name.Name
}

func TestEveryWriterOfASellerEntryLooksAtTheDebt(t *testing.T) {
	writes, looks := map[string]bool{}, map[string]int{}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			slices.Contains([]string{"books", "storetest"}, filepath.Base(filepath.Dir(path))) {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "books" && sel.Sel.Name == "Write" {
					writes[funcName(f)] = true
				}
				if sel.Sel.Name == "AfterEntries" && funcName(f) != "(*InMemoryLedgerRepository).AfterEntries" {
					looks[funcName(f)]++
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := slices.Sorted(maps.Keys(writes)), slices.Sorted(maps.Keys(debtWriters)); !slices.Equal(got, want) {
		t.Errorf("callers of books.Write = %q, want %q", got, want)
	}
	want := map[string]int{}
	for name, w := range debtWriters {
		if (w.looksIn == "") == (w.why == "") {
			t.Errorf("%s needs the function that calls AfterEntries or the reason why none does", name)
		}
		if w.looksIn != "" {
			want[w.looksIn] = 1
		}
	}
	if !maps.Equal(looks, want) {
		t.Errorf("calls of AfterEntries = %v, want %v", looks, want)
	}
}
