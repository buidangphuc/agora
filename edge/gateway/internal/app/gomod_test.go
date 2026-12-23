package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

func serviceRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestMakefileIncludesSharedTargets(t *testing.T) {
	root := serviceRoot(t)
	for _, name := range []string{"Makefile", "make", ".golangci.yml"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("team-gateway must not hold its own %s (stat err: %v)", name, err)
		}
	}

	cmd := exec.Command("make", "help")
	cmd.Dir = filepath.Join(root, "..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make help failed: %v\n%s", err, out)
	}
	for _, target := range []string{"check", "lint", "test", "check-env", "docker"} {
		if !regexp.MustCompile(`(?m)^\s*` + target + `\s`).Match(out) {
			t.Errorf("make help must list target %q; output:\n%s", target, out)
		}
	}
}
