package proto_test

import (
	"encoding/json"
	"go/ast"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

type refusalRow struct {
	Domain   string   `json:"domain"`
	Reason   string   `json:"reason"`
	Code     string   `json:"code"`
	Audience []string `json:"audience"`
	Metadata []string `json:"metadata"`
}

type refusal struct{ domain, reason, code string }

type refusalHelper struct {
	domain, code      string
	reasonArg, codeAt int
}

func sharedRefusals(t *testing.T) []refusalRow {
	t.Helper()
	raw, err := os.ReadFile("testdata/refusal-reasons.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []refusalRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func parameterIndex(fn *ast.FuncDecl, e ast.Expr) int {
	id, ok := e.(*ast.Ident)
	if !ok {
		return -1
	}
	i := 0
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			if name.Name == id.Name {
				return i
			}
			i++
		}
	}
	return -1
}

func fieldsOf(lit *ast.CompositeLit) map[string]ast.Expr {
	out := map[string]ast.Expr{}
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok {
				out[key.Name] = kv.Value
			}
		}
	}
	return out
}

func calledName(file *ast.File, call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return file.Name.Name + "." + fun.Name
	case *ast.SelectorExpr:
		if pkg, ok := fun.X.(*ast.Ident); ok {
			return pkg.Name + "." + fun.Sel.Name
		}
	}
	return ""
}

func grpcCode(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "codes" {
			return sel.Sel.Name
		}
	}
	return ""
}

func emittedRefusals(t *testing.T, root string) map[refusal]bool {
	t.Helper()
	pkgs := productionPackages(t, root)
	constants := map[string]string{}
	for _, pkg := range pkgs {
		for _, file := range pkg.files {
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range gen.Specs {
					value, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range value.Names {
						if i < len(value.Values) {
							if text, ok := pkg.text(value.Values[i]); ok {
								constants[file.Name.Name+"."+name.Name] = text
							}
						}
					}
				}
			}
		}
	}
	textOf := func(pkg sourcePackage, e ast.Expr) (string, bool) {
		if text, ok := pkg.text(e); ok {
			return text, true
		}
		if sel, ok := e.(*ast.SelectorExpr); ok {
			if alias, ok := sel.X.(*ast.Ident); ok {
				text, ok := constants[alias.Name+"."+sel.Sel.Name]
				return text, ok
			}
		}
		return "", false
	}

	out := map[refusal]bool{}
	helpers := map[string]refusalHelper{}
	add := func(r refusal, where string) {
		if r.domain == "" || r.reason == "" || r.code == "" {
			t.Errorf("%s: cannot read the refusal %+v", where, r)
			return
		}
		out[r] = true
	}
	for _, pkg := range pkgs {
		for _, file := range pkg.files {
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok {
					ast.Inspect(gen, func(n ast.Node) bool {
						lit, ok := n.(*ast.CompositeLit)
						if !ok {
							return true
						}
						fields := fieldsOf(lit)
						if fields["Reason"] == nil || fields["Domain"] == nil {
							return true
						}
						reason, _ := textOf(pkg, fields["Reason"])
						domain, _ := textOf(pkg, fields["Domain"])
						add(refusal{domain, reason, grpcCode(fields["Code"])}, pkg.dir)
						return true
					})
					continue
				}
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				var statusCode ast.Expr
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && calledName(file, call) == "status.New" {
						statusCode = call.Args[0]
					}
					lit, ok := n.(*ast.CompositeLit)
					if !ok {
						return true
					}
					fields := fieldsOf(lit)
					reason, domain := fields["Reason"], fields["Domain"]
					if reason == nil || domain == nil {
						return true
					}
					code := fields["Code"]
					if code == nil {
						code = statusCode
					}
					where := pkg.dir + "." + fn.Name.Name
					domainText, _ := textOf(pkg, domain)
					if at := parameterIndex(fn, reason); at >= 0 {
						h := refusalHelper{domain: domainText, reasonArg: at, codeAt: parameterIndex(fn, code)}
						if h.codeAt < 0 {
							h.code = grpcCode(code)
						}
						if h.codeAt < 0 && h.code == "" {
							t.Errorf("%s: the refusal helper takes no gRPC code", where)
							return true
						}
						helpers[file.Name.Name+"."+fn.Name.Name] = h
						return true
					}
					reasonText, _ := textOf(pkg, reason)
					add(refusal{domainText, reasonText, grpcCode(code)}, where)
					return true
				})
			}
		}
	}
	for _, pkg := range pkgs {
		for _, file := range pkg.files {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				h, ok := helpers[calledName(file, call)]
				if !ok {
					return true
				}
				reason, _ := textOf(pkg, call.Args[h.reasonArg])
				code := h.code
				if h.codeAt >= 0 {
					code = grpcCode(call.Args[h.codeAt])
				}
				add(refusal{h.domain, reason, code}, pkg.dir)
				return true
			})
		}
	}
	return out
}

var refusingServices = map[string]string{
	"chat":               "../contexts/messaging/chat",
	"engagement":         "../contexts/community/engagement",
	"eval":               "../contexts/ai/eval",
	"identity":           "../contexts/identity/identity",
	"identity.platform":  "../contexts/identity/identity",
	"listing":            "../contexts/catalog/listing",
	"logistics":          "../contexts/logistics/logistics",
	"notification":       "../contexts/messaging/notification",
	"order":              "../contexts/ordering/order",
	"payment":            "../contexts/payment/payment",
	"promotion.platform": "../contexts/growth/promotion",
	"referral":           "../contexts/growth/referral",
	"search":             "../contexts/catalog/search",
	"shop":               "../contexts/shop/shop",
	"verification":       "../contexts/identity/verification",
}

var pythonRefusingServices = map[string]string{
	"ai": "../contexts/ai/ai/app/transport/grpc/errors.py",
}

var pythonReason = regexp.MustCompile(`(?m)^[A-Z_]+ = "([A-Z]+(?:_[A-Z]+)+)"$`)

func TestTheReasonsOfThePythonServicesAreInTheTableTheAppsRead(t *testing.T) {
	rows := sharedRefusals(t)
	for domain, path := range pythonRefusingServices {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var emitted, table []string
		for _, m := range pythonReason.FindAllStringSubmatch(string(source), -1) {
			emitted = append(emitted, m[1])
		}
		for _, row := range rows {
			if row.Domain == domain {
				table = append(table, row.Reason)
			}
		}
		slices.Sort(emitted)
		slices.Sort(table)
		if !slices.Equal(emitted, table) {
			t.Errorf("%s sends %v, refusal-reasons.json has %v", domain, emitted, table)
		}
	}
}

func TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead(t *testing.T) {
	rows := sharedRefusals(t)
	roots := map[string][]string{}
	for domain, root := range refusingServices {
		roots[root] = append(roots[root], domain)
	}
	for root, domains := range roots {
		t.Run(filepath.Base(root), func(t *testing.T) {
			table := map[refusal]bool{}
			for _, row := range rows {
				if slices.Contains(domains, row.Domain) {
					table[refusal{row.Domain, row.Reason, row.Code}] = true
				}
			}
			emitted := emittedRefusals(t, root)
			for r := range emitted {
				if !table[r] {
					t.Errorf("the service sends %+v, which is not in refusal-reasons.json", r)
				}
			}
			for r := range table {
				if !emitted[r] {
					t.Errorf("refusal-reasons.json has %+v, which the service never sends", r)
				}
			}
		})
	}
}

func TestEveryRefusalRowNamesAnAppThatShowsIt(t *testing.T) {
	apps := []string{"admin", "buyer", "seller", "shipping"}
	seen := map[string]bool{}
	for _, row := range sharedRefusals(t) {
		if refusingServices[row.Domain] == "" && pythonRefusingServices[row.Domain] == "" {
			t.Errorf("%s has the domain %q, want one of %v", row.Reason, row.Domain, slices.Sorted(maps.Keys(refusingServices)))
		}
		if len(row.Audience) == 0 {
			t.Errorf("%s/%s names no app", row.Domain, row.Reason)
		}
		for _, app := range row.Audience {
			if app == "none" && len(row.Audience) == 1 {
				continue
			}
			if !slices.Contains(apps, app) {
				t.Errorf("%s/%s names the unknown app %q", row.Domain, row.Reason, app)
			}
		}
		if key := row.Domain + "/" + row.Reason; seen[key] {
			t.Errorf("%s is listed twice", key)
		} else {
			seen[key] = true
		}
	}
}
