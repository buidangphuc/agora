package docs

import (
	"os"
	"testing"
)

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMakefileUsesSharedFiles(t *testing.T) {
	// Scenario: Engagement SDK: Makefile uses the shared files
	for _, name := range []string{"Makefile", "make", ".golangci.yml"} {
		if _, err := os.Stat("../../" + name); !os.IsNotExist(err) {
			t.Errorf("service must not carry its own %s (stat err = %v)", name, err)
		}
	}
}
