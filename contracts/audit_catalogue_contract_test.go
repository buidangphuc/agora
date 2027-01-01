package proto_test

import (
	"encoding/json"
	"go/ast"
	"go/token"
	"os"
	"slices"
	"testing"
)

var auditNamesWithoutAWriter = map[string]string{
	"shipment.admin_create":     "rows of older versions carry it",
	"return.dispute_hold_close": "order writes it with CloseDisputeHold of change dispute-holds-in-order",
}

type auditCatalogue struct {
	Actions     []string `json:"actions"`
	TargetTypes []string `json:"target_types"`
}

func sharedAuditCatalogue(t *testing.T) auditCatalogue {
	t.Helper()
	raw, err := os.ReadFile("testdata/audit-catalogue.json")
	if err != nil {
		t.Fatal(err)
	}
	var out auditCatalogue
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func auditxConstants(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, pkg := range productionPackages(t, "../packages/go/pkg/auditx") {
		for _, file := range pkg.files {
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					value := spec.(*ast.ValueSpec)
					for i, name := range value.Names {
						if text, ok := pkg.text(value.Values[i]); ok {
							out[name.Name] = text
						}
					}
				}
			}
		}
	}
	return out
}

func TestEveryAuditEventUsesTheCatalogueConstants(t *testing.T) {
	want := sharedAuditCatalogue(t)
	constants := auditxConstants(t)
	used := map[string]bool{}
	for _, pkg := range productionPackages(t, "../contexts", "../edge") {
		for _, file := range pkg.files {
			ast.Inspect(file, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.BasicLit:
					if text, ok := pkg.text(node); ok && slices.Contains(want.Actions, text) {
						t.Errorf("%s: %q is a literal, want a constant of auditx", pkg.dir, text)
					}
				case *ast.SelectorExpr:
					if alias, ok := node.X.(*ast.Ident); ok && alias.Name == "auditx" {
						used[constants[node.Sel.Name]] = true
					}
				case *ast.CompositeLit:
					sel, ok := node.Type.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "Event" {
						return true
					}
					if alias, ok := sel.X.(*ast.Ident); !ok || alias.Name != "auditx" {
						return true
					}
					for _, field := range []string{"Action", "TargetType"} {
						if text, ok := pkg.text(fieldsOf(node)[field]); ok {
							t.Errorf("%s: %s is the literal %q, want a constant of auditx", pkg.dir, field, text)
						}
					}
				}
				return true
			})
		}
	}
	for _, name := range slices.Concat(want.Actions, want.TargetTypes) {
		switch {
		case !used[name] && auditNamesWithoutAWriter[name] == "":
			t.Errorf("audit-catalogue.json has %q, which no service writes", name)
		case used[name] && auditNamesWithoutAWriter[name] != "":
			t.Errorf("%q is written now: remove it from auditNamesWithoutAWriter", name)
		}
	}
}
