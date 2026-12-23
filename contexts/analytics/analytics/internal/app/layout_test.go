package app_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func serviceRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve service root: %v", err)
	}
	return root
}

func TestNoVendoredSDKOrLocalLintCopy(t *testing.T) {
	root := serviceRoot(t)
	if _, err := os.Stat(filepath.Join(root, "third_party")); !os.IsNotExist(err) {
		t.Errorf("third_party must not exist (stat err: %v)", err)
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == "generated" || n == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if n := d.Name(); n == ".golangci.yml" || n == ".golangci.yaml" || n == "go-service.mk" {
			t.Errorf("copy of shared file must not exist: %s", path)
		}
		return nil
	})
}

func TestMakefileReferencesSharedFiles(t *testing.T) {
	root := serviceRoot(t)
	if _, err := os.Stat(filepath.Join(root, "Makefile")); !os.IsNotExist(err) {
		t.Errorf("team-analytics must not hold its own Makefile (stat err: %v)", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "..", "..", "..", "Makefile"))
	if err != nil {
		t.Fatalf("read root Makefile: %v", err)
	}
	if !regexp.MustCompile(`(?m)^BIN_team-analytics\s*:=\s*consumer\s*$`).Match(raw) {
		t.Errorf("root Makefile must run the consumer by default for team-analytics")
	}
	for _, bin := range []string{"consumer", "ga4-relay", "ga4import", "listing-replay"} {
		if _, err := os.Stat(filepath.Join(root, "cmd", bin, "main.go")); err != nil {
			t.Errorf("binary %s is missing: %v", bin, err)
		}
	}
}

func TestCmdMainsOnlyCallApp(t *testing.T) {
	root := serviceRoot(t)
	forbidden := []string{"/internal/warehouse", "/internal/query", "/internal/events", "github.com/twmb/franz-go"}
	fset := token.NewFileSet()
	for _, bin := range []string{"consumer", "ga4-relay", "ga4import"} {
		path := filepath.Join(root, "cmd", bin, "main.go")
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			continue
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			for _, bad := range forbidden {
				if strings.Contains(p, bad) {
					t.Errorf("cmd/%s/main.go imports %s", bin, p)
				}
			}
		}
	}
}
