package app_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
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

func TestLayoutFollowsADR0016(t *testing.T) {
	root := serviceRoot(t)
	internalDir := filepath.Join(root, "internal")

	for _, name := range []string{"handler", "service", "repository", "interceptor", "grpcserver", "bootstrap", "observability"} {
		if _, err := os.Stat(filepath.Join(internalDir, name)); !os.IsNotExist(err) {
			t.Errorf("internal/%s must not exist (stat err: %v)", name, err)
		}
	}
	for _, name := range []string{"app", "config", "rpc", "identity", "store", "events", "upstream", "token", "authz"} {
		info, err := os.Stat(filepath.Join(internalDir, name))
		if err != nil || !info.IsDir() {
			t.Errorf("internal/%s must exist as a directory (err: %v)", name, err)
		}
	}
	if info, err := os.Stat(filepath.Join(root, "cmd", "server", "main.go")); err != nil || info.IsDir() {
		t.Errorf("cmd/server/main.go must exist (err: %v)", err)
	}

	domainDir := filepath.Join(internalDir, "identity")
	fset := token.NewFileSet()
	_ = filepath.WalkDir(domainDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Errorf("parse %s: %v", path, perr)
			return nil
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == "google.golang.org/grpc" || strings.HasPrefix(p, "google.golang.org/grpc/") {
				t.Errorf("%s imports %s; internal/identity must stay transport-free", path, p)
			}
		}
		return nil
	})
}

func TestMakefileUsesSharedFiles(t *testing.T) {
	root := serviceRoot(t)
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
		if n := d.Name(); n == "Makefile" || n == ".golangci.yml" || n == ".golangci.yaml" || n == "go-service.mk" {
			t.Errorf("own make or lint file must not exist: %s", path)
		}
		return nil
	})
}
