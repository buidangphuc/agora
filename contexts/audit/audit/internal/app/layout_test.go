package app

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const rootModule = "github.com/buidangphuc/agora"

var lintToolRe = regexp.MustCompile(`(?m)^\s*(?:tool\s+)?github\.com/golangci/golangci-lint/v2/cmd/golangci-lint\s*$`)

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func absent(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err == nil {
		return false
	}
	if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return true
}

func TestServiceBelongsToTheRootModule(t *testing.T) {
	root := serviceRoot(t)
	for _, own := range []string{"go.mod", "go.sum", "buf.gen.yaml", "Dockerfile", "third_party"} {
		if !absent(t, filepath.Join(root, own)) {
			t.Errorf("%s must not exist in a unit of the root module", own)
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "..", "..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	module, rest, _ := strings.Cut(string(b), "\n")
	if module != "module "+rootModule {
		t.Errorf("root go.mod starts with %q, want module %s", module, rootModule)
	}
	for _, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(line, "replace") || strings.Contains(line, rootModule+"/") {
			t.Errorf("root go.mod must hold no replace and no released copy of its own packages: %q", line)
		}
	}
	if !lintToolRe.MatchString(rest) {
		t.Error("root go.mod must pin golangci-lint as a tool")
	}
}

func TestLayoutFollowsADR0016(t *testing.T) {
	root := serviceRoot(t)
	for _, legacy := range []string{"handler", "service", "repository", "interceptor", "grpcserver"} {
		if !absent(t, filepath.Join(root, "internal", legacy)) {
			t.Errorf("internal/%s must not exist", legacy)
		}
	}
	dir := filepath.Join(root, "internal", "audit")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("internal/audit must exist: %v", err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == "google.golang.org/grpc" || strings.HasPrefix(p, "google.golang.org/grpc/") ||
				strings.Contains(p, "/packages/go/gen/") {
				t.Errorf("internal/audit/%s imports transport package %s", e.Name(), p)
			}
		}
	}
}

func TestMakefileUsesSharedFiles(t *testing.T) {
	root := serviceRoot(t)
	for _, name := range []string{"Makefile", ".golangci.yml", "go-service.mk"} {
		err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if !info.IsDir() && info.Name() == name {
				t.Errorf("%s must not exist under team-audit", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
