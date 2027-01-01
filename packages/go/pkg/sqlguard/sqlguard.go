package sqlguard

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	column    = `(?:\b\w*(?:status|state|kind|type|source|scope|reason|method)\w*|\b(?:\w*_)?(?:verdict|mode)\b)(?:\s*::\s*\w+)?`
	jsonText  = `\bjson_extract_string\s*\(\s*[\w.]+\s*,\s*'\$\.\w+'\s*\)`
	coalesce  = `(?:\bcoalesce\s*\(\s*(?:\w+\.)?` + column + `\s*,\s*(?:'[^']*'|\$[0-9]+)\s*\)|` + column + `|` + jsonText + `)`
	reversed  = `'[a-z0-9_][^']*'\s*(?:=|<>|!=)\s*(?:any|all|some)\s*\(\s*(?:\w+\.)?[a-z_]\w*`
	value     = `(?:'\{?"?[a-z0-9_][^']*'|[0-9]+)`
	parameter = `\$[0-9]+(?:\s*::\s*\w+)?(?:\s*(?:=|<>|!=)|\s+(?:not\s+)?in\b)`
	earlier   = `(?:(?:\$[0-9]+(?:::\w+)?|''|[a-z_][\w.]*)\s*,\s*)*`
	operator  = `(?:\s*(?:=|<>|!=|<=|>=|<|>)|\s+(?:not\s+)?in\b|\s+is\s+(?:not\s+)?distinct\s+from\b)`
	list      = `\s*(?:(?:any|all|some)\b\s*)?(?:\(\s*)?(?:array\s*\[\s*)?` + earlier
)

var typed = regexp.MustCompile(`(?i)(?:` +
	`\bcase\s+(?:coalesce\s*\(\s*)?(?:\w+\.)?` + column + `(?:\s*,\s*'[^']*'\s*\))?\s+when\s+` + value +
	`|` + coalesce + operator + list + value +
	`|` + parameter + list + value +
	`|` + reversed + `)`)

// Allow is one finding that stays, named by its file under the checked directory and its text.
type Allow struct {
	File, Text, Reason string
}

// Finding is one comparison or write of a code column with a typed number or word.
type Finding struct {
	File string
	Line int
	Text string
}

// Find reads the string literals of the Go sources under dir, tests left out.
func Find(dir string, allowed ...Allow) ([]Finding, error) {
	var found []Finding
	files := 0
	used := make([]bool, len(allowed))
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files++
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		all, err := findInFile(path, filepath.ToSlash(name))
		if err != nil {
			return err
		}
	next:
		for _, f := range all {
			for i, a := range allowed {
				if a.File == f.File && a.Text == f.Text {
					used[i] = true
					continue next
				}
			}
			found = append(found, f)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if files == 0 {
		return nil, errors.New("no Go source under " + dir)
	}
	for i, a := range allowed {
		if a.Reason == "" || !used[i] {
			return nil, fmt.Errorf("allow entry %s %q has no reason or matches nothing", a.File, a.Text)
		}
	}
	return found, nil
}

func findInFile(path, name string) ([]Finding, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var found []Finding
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		for _, at := range typed.FindAllStringIndex(text, -1) {
			found = append(found, Finding{
				File: name,
				Line: set.Position(lit.Pos()).Line + strings.Count(text[:at[0]], "\n"),
				Text: text[at[0]:at[1]],
			})
		}
		return true
	})
	return found, nil
}

// Check fails t for every finding under dir.
func Check(t testing.TB, dir string, allowed ...Allow) {
	t.Helper()
	found, err := Find(dir, allowed...)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Errorf("%s:%d types a code value into SQL: %s", f.File, f.Line, f.Text)
	}
}
