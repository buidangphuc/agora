package proto_test

import (
	"go/ast"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

var metadataWithoutAnchor = map[string][]string{
	"catalog/listing/internal/rpc.withDetail sku": {"SKU_TAKEN"},
}

var passedThrough = map[string]bool{
	"catalog/listing/internal/listing.limitError": true,
	"shop/shop/internal/rpc.refusal":              true,
	"ai/eval/internal/rpc.refuse":                 true,
	"identity/identity/internal/rpc.backoffRule":  true,
}

var pythonMetadata = regexp.MustCompile(`ErrorInfo\(\s*reason=([A-Z_]+),\s*domain=\w+,\s*metadata=\{([^}]*)\}`)

var pythonKey = regexp.MustCompile(`"(\w+)":`)

type set map[string]bool

func (s set) add(more ...string) {
	for _, m := range more {
		s[m] = true
	}
}

type metadataScan struct {
	reasons set
	texts   map[string]string
	returns map[string]set
	writers map[string]set
	carries map[string]set
	links   map[string]set
	facts   map[string]set
	loose   map[string]set
	opaque  set
}

func sentinelName(e ast.Expr) string {
	name := ""
	switch x := e.(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	}
	rest, ok := strings.CutPrefix(name, "Err")
	if !ok {
		rest, ok = strings.CutPrefix(name, "err")
	}
	if ok && rest != "" && unicode.IsUpper(rune(rest[0])) {
		return name
	}
	return ""
}

func (s *metadataScan) text(pkg sourcePackage, e ast.Expr) string {
	if text, ok := pkg.text(e); ok {
		return text
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if alias, ok := sel.X.(*ast.Ident); ok {
			return s.texts[alias.Name+"."+sel.Sel.Name]
		}
	}
	return ""
}

func (s *metadataScan) anchorsIn(pkg sourcePackage, n ast.Node) (reasons, sentinels set) {
	reasons, sentinels = set{}, set{}
	ast.Inspect(n, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if text := s.text(pkg, e); s.reasons[text] {
			reasons.add(text)
		}
		if name := sentinelName(e); name != "" {
			sentinels.add(name)
		}
		_, selector := e.(*ast.SelectorExpr)
		return !selector
	})
	return reasons, sentinels
}

func (s *metadataScan) keys(pkg sourcePackage, file *ast.File, fn ast.Node, e ast.Expr) set {
	out := set{}
	switch x := e.(type) {
	case *ast.CompositeLit:
		if types.ExprString(x.Type) != "map[string]string" {
			return out
		}
		for _, elt := range x.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				out.add(s.text(pkg, kv.Key))
			}
		}
	case *ast.CallExpr:
		maps.Copy(out, s.returns[calledName(file, x)])
	case *ast.Ident:
		ast.Inspect(fn, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				for i, left := range node.Lhs {
					if index, ok := left.(*ast.IndexExpr); ok && types.ExprString(index.X) == x.Name {
						out.add(s.text(pkg, index.Index))
					}
					if id, ok := left.(*ast.Ident); ok && id.Name == x.Name && i < len(node.Rhs) {
						if _, again := node.Rhs[i].(*ast.Ident); !again {
							maps.Copy(out, s.keys(pkg, file, fn, node.Rhs[i]))
						}
					}
				}
			case *ast.ValueSpec:
				for i, name := range node.Names {
					if name.Name == x.Name && i < len(node.Values) {
						maps.Copy(out, s.keys(pkg, file, fn, node.Values[i]))
					}
				}
			}
			return true
		})
	}
	return out
}

func (s *metadataScan) read(pkg sourcePackage, file *ast.File, name string, decl ast.Node, e ast.Expr) set {
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		return set{}
	}
	keys := s.keys(pkg, file, decl, e)
	lit, literal := e.(*ast.CompositeLit)
	if keys[""] || len(keys) == 0 && !(literal && len(lit.Elts) == 0) {
		s.opaque.add(pkg.dir + "." + name)
		delete(keys, "")
	}
	return keys
}

func into(m map[string]set, at string, values set) {
	if len(values) == 0 {
		return
	}
	if m[at] == nil {
		m[at] = set{}
	}
	maps.Copy(m[at], values)
}

func guards(pkg sourcePackage, fn ast.Node) map[ast.Node]set {
	out := map[ast.Node]set{}
	ast.Inspect(fn, func(n ast.Node) bool {
		branch, ok := n.(*ast.IfStmt)
		if !ok {
			return true
		}
		found := set{}
		ast.Inspect(branch.Cond, func(n ast.Node) bool {
			if not, ok := n.(*ast.UnaryExpr); ok && not.Op.String() == "!" {
				return false
			}
			if call, ok := n.(*ast.CallExpr); ok && types.ExprString(call.Fun) == "errors.Is" {
				if name := sentinelName(call.Args[1]); name != "" {
					found.add(name)
				}
			}
			return true
		})
		ast.Inspect(branch.Body, func(inside ast.Node) bool {
			if inside != nil && len(found) > 0 {
				out[inside] = found
			}
			return true
		})
		return true
	})
	return out
}

func eachFunc(pkgs []sourcePackage, visit func(sourcePackage, *ast.File, string, ast.Node)) {
	for _, pkg := range pkgs {
		for _, file := range pkg.files {
			for _, decl := range file.Decls {
				name := ""
				if fn, ok := decl.(*ast.FuncDecl); ok {
					name = fn.Name.Name
				}
				visit(pkg, file, name, decl)
			}
		}
	}
}

func (s *metadataScan) helpers(pkg sourcePackage, file *ast.File, name string, decl ast.Node) {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok || fn.Body == nil {
		return
	}
	at := file.Name.Name + "." + name
	written := set{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.ReturnStmt:
			for _, result := range node.Results {
				into(s.returns, at, s.keys(pkg, file, fn, result))
			}
		case *ast.AssignStmt:
			for i, left := range node.Lhs {
				if sel, ok := left.(*ast.SelectorExpr); ok && sel.Sel.Name == "Metadata" && i < len(node.Rhs) {
					maps.Copy(written, s.keys(pkg, file, fn, node.Rhs[i]))
				}
				if index, ok := left.(*ast.IndexExpr); ok {
					if sel, ok := index.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Metadata" {
						written.add(s.text(pkg, index.Index))
					}
				}
			}
		}
		return true
	})
	reasons, _ := s.anchorsIn(pkg, fn.Body)
	ast.Inspect(fn, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if ok && fieldsOf(lit)["Reason"] != nil && fieldsOf(lit)["Metadata"] != nil {
			into(s.carries, at, reasons)
		}
		return true
	})
	if len(written) == 0 {
		return
	}
	if len(reasons) == 0 {
		into(s.writers, at, written)
	}
	for reason := range reasons {
		into(s.facts, reason, written)
	}
}

func (s *metadataScan) sites(pkg sourcePackage, file *ast.File, name string, decl ast.Node) {
	guarded := guards(pkg, decl)
	attach := func(n ast.Node, subject ast.Node, keys set) {
		if len(keys) == 0 {
			return
		}
		reasons, sentinels := s.anchorsIn(pkg, subject)
		if len(reasons) == 0 && len(sentinels) == 0 {
			sentinels = guarded[n]
		}
		for reason := range reasons {
			into(s.facts, reason, keys)
		}
		if len(reasons) > 0 {
			return
		}
		for sentinel := range sentinels {
			into(s.facts, sentinel, keys)
		}
		if len(sentinels) == 0 {
			for key := range keys {
				into(s.loose, pkg.dir+"."+name+" "+key, set{key: true})
			}
		}
	}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, left := range node.Lhs {
				if index, ok := left.(*ast.IndexExpr); ok && types.ExprString(index.X) == "meta" && name == "withDetail" {
					if key := s.text(pkg, index.Index); key != "" {
						into(s.loose, pkg.dir+"."+name+" "+key, set{key: true})
					}
				}
			}
		case *ast.CompositeLit:
			f := fieldsOf(node)
			if f["Reason"] != nil {
				reason := s.text(pkg, f["Reason"])
				if f["Target"] != nil {
					if target := sentinelName(f["Target"]); target != "" {
						into(s.links, target, set{reason: true})
					}
				}
				for sentinel := range guarded[n] {
					into(s.links, sentinel, set{reason: true})
				}
				if f["Metadata"] != nil {
					keys := s.read(pkg, file, name, decl, f["Metadata"])
					if s.reasons[reason] {
						into(s.facts, reason, keys)
					}
				}
			}
			if f["Cause"] != nil && f["Facts"] != nil {
				attach(node, f["Cause"], s.read(pkg, file, name, decl, f["Facts"]))
			}
			if f["Err"] != nil && f["Meta"] != nil {
				attach(node, f["Err"], s.read(pkg, file, name, decl, f["Meta"]))
			}
		case *ast.CallExpr:
			called := calledName(file, node)
			reasons, sentinels := set{}, set{}
			keys := set{}
			for _, arg := range node.Args {
				r, e := s.anchorsIn(pkg, arg)
				maps.Copy(reasons, r)
				maps.Copy(sentinels, e)
				maps.Copy(keys, s.keys(pkg, file, decl, arg))
			}
			if len(reasons) == 1 {
				for sentinel := range sentinels {
					into(s.links, sentinel, reasons)
				}
			}
			maps.Copy(keys, s.writers[called])
			if local, ok := node.Fun.(*ast.Ident); ok && passedThrough[strings.TrimPrefix(pkg.dir, "../contexts/")+"."+local.Name] {
				last := node.Args[len(node.Args)-1]
				if local.Name == "limitError" {
					if s.text(pkg, node.Args[1]) == "" {
						s.opaque.add(pkg.dir + "." + name)
					}
				} else {
					s.read(pkg, file, name, decl, last)
				}
			}
			switch {
			case called == "refusal.With":
				attach(node, node.Args[0], s.read(pkg, file, name, decl, node.Args[1]))
			case strings.HasSuffix(called, ".limitError"):
				if key := s.text(pkg, node.Args[1]); key != "" {
					attach(node, node.Args[0], set{key: true})
				}
			case len(s.carries[called]) > 0:
				for reason := range s.carries[called] {
					into(s.facts, reason, keys)
				}
			case len(reasons) > 0 || len(s.writers[called]) > 0:
				attach(node, node, keys)
			case called == file.Name.Name+".withMetadata":
				attach(node, node.Args[0], keys)
			}
		}
		return true
	})
}

func sentMetadata(t *testing.T, root string, reasons set) (map[string]set, map[string]set, set) {
	t.Helper()
	pkgs := slices.DeleteFunc(productionPackages(t, root), func(p sourcePackage) bool { return strings.HasSuffix(p.dir, "/fake") })
	s := &metadataScan{reasons: reasons, texts: map[string]string{}, returns: map[string]set{}, writers: map[string]set{},
		carries: map[string]set{}, links: map[string]set{}, facts: map[string]set{}, loose: map[string]set{}, opaque: set{}}
	for _, pkg := range pkgs {
		for _, file := range pkg.files {
			ast.Inspect(file, func(n ast.Node) bool {
				if value, ok := n.(*ast.ValueSpec); ok {
					for i, name := range value.Names {
						if i < len(value.Values) {
							if text, ok := pkg.text(value.Values[i]); ok {
								s.texts[file.Name.Name+"."+name.Name] = text
							}
						}
					}
				}
				return true
			})
		}
	}
	eachFunc(pkgs, s.helpers)
	eachFunc(pkgs, s.sites)
	sent := map[string]set{}
	for anchor, keys := range s.facts {
		if reasons[anchor] {
			into(sent, anchor, keys)
			continue
		}
		if len(s.links[anchor]) == 0 {
			t.Errorf("%s: %s carries %v, but no rule gives it a reason", root, anchor, slices.Sorted(maps.Keys(keys)))
		}
		for reason := range s.links[anchor] {
			into(sent, reason, keys)
		}
	}
	return sent, s.loose, s.opaque
}

func sharedMetadata(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, row := range sharedRefusals(t) {
		if row.Metadata == nil {
			t.Errorf("%s/%s has no metadata list", row.Domain, row.Reason)
		}
		out[row.Domain+"/"+row.Reason] = slices.Sorted(slices.Values(row.Metadata))
	}
	return out
}

func TestEveryRefusalRowNamesTheMetadataTheServiceSends(t *testing.T) {
	table := sharedMetadata(t)
	roots := map[string][]string{}
	for domain, root := range refusingServices {
		roots[root] = append(roots[root], domain)
	}
	used := set{}
	sent := map[string]set{}
	for root, domains := range roots {
		reasons := set{}
		owner := map[string]string{}
		for _, row := range sharedRefusals(t) {
			if slices.Contains(domains, row.Domain) {
				reasons.add(row.Reason)
				owner[row.Reason] = row.Domain
			}
		}
		found, loose, opaque := sentMetadata(t, root, reasons)
		for where := range opaque {
			short := strings.TrimPrefix(where, "../contexts/")
			if !passedThrough[short] {
				t.Errorf("%s: metadata with keys that the scan cannot read", short)
			}
			used.add(short)
		}
		for where, keys := range loose {
			short := strings.TrimPrefix(where, "../contexts/")
			if len(metadataWithoutAnchor[short]) == 0 {
				t.Errorf("%s: metadata that the scan cannot give to a reason", short)
				continue
			}
			used.add(short)
			for _, reason := range metadataWithoutAnchor[short] {
				into(found, reason, keys)
			}
		}
		for reason, keys := range found {
			into(sent, owner[reason]+"/"+reason, keys)
		}
	}
	for where := range metadataWithoutAnchor {
		if !used[where] {
			t.Errorf("%s is listed, but no such metadata is written", where)
		}
	}
	for where := range passedThrough {
		if !used[where] {
			t.Errorf("%s is listed, but it passes no metadata on", where)
		}
	}
	for domain, path := range pythonRefusingServices {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range pythonMetadata.FindAllStringSubmatch(string(source), -1) {
			for _, key := range pythonKey.FindAllStringSubmatch(m[2], -1) {
				into(sent, domain+"/"+m[1], set{key[1]: true})
			}
		}
	}
	for _, row := range slices.Sorted(maps.Keys(table)) {
		got := slices.Sorted(maps.Keys(sent[row]))
		if !slices.Equal(got, table[row]) {
			t.Errorf("%s: the service sends %s, the row names %s", row, quoted(got), quoted(table[row]))
		}
	}
}

func quoted(keys []string) string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = strconv.Quote(k)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func TestTheScanReportsMetadataItCannotRead(t *testing.T) {
	root := t.TempDir()
	source := `package broken

var rule = Rule{Target: ErrBroken, Reason: "BROKEN"}

func detail(owner string) error {
	return &DetailError{Err: ErrBroken, Meta: map[string]string{"owner_id": owner}}
}

func private(c Campaign) error { return refusal.With(ErrSpent, c.PrivateFacts) }

func facts(c Campaign) error { return &Refused{Cause: ErrShort, Facts: c.PrivateFacts} }

func param(meta map[string]string) Rule { return Rule{Reason: "BROKEN", Metadata: meta} }

func info(c Campaign) any { return &ErrorInfo{Reason: "BROKEN", Metadata: c.PrivateFacts} }
`
	if err := os.WriteFile(filepath.Join(root, "broken.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	found, _, opaque := sentMetadata(t, root, set{"BROKEN": true})
	dir := filepath.ToSlash(root)
	for _, name := range []string{"private", "facts", "param", "info"} {
		if !opaque[dir+"."+name] {
			t.Errorf("%s: unreadable metadata is not reported", name)
		}
	}
	if !found["BROKEN"]["owner_id"] {
		t.Errorf("the key of a detail literal is not found: %v", found)
	}
}
