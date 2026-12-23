package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(serviceRoot(t), rel))
	if err != nil {
		t.Fatalf("%s must exist: %v", rel, err)
	}
	return string(b)
}

func TestScaffoldLayout_EO16(t *testing.T) {
	root := serviceRoot(t)
	for _, rel := range []string{
		"cmd/server/main.go",
		"internal/app",
		"internal/config",
		"internal/store",
		"internal/rpc",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("%s must exist: %v", rel, err)
		}
	}
}

func TestScaffoldMakefileUsesSharedFiles_EO16(t *testing.T) {
	root := serviceRoot(t)
	for _, name := range []string{"Makefile", "make", ".golangci.yml"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("team-eval must not hold its own %s (stat err: %v)", name, err)
		}
	}
}
