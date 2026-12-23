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

func TestNoVendoredSDKOrCopiedBuildFiles(t *testing.T) {
	root := serviceRoot(t)
	for _, p := range []string{"third_party", "Makefile", "make", ".golangci.yml"} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s must not exist", p)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
