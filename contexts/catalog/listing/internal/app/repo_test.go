package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readServiceFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(serviceRoot(t), name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}

func TestMakefileUsesSharedBuildFiles(t *testing.T) {
	root := serviceRoot(t)
	for _, gone := range []string{"Makefile", ".golangci.yml", "make"} {
		if _, err := os.Stat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Errorf("contexts/catalog/listing/%s must not exist (stat err: %v)", gone, err)
		}
	}
}

func TestReadmeDropsEnableFlags(t *testing.T) {
	readme := readServiceFile(t, "README.md")
	for _, flag := range []string{"KAFKA_ENABLED", "OUTBOX_ENABLED", "IDENTITY_CONSUMER_ENABLED", "DATABASE_ENABLED"} {
		if strings.Contains(readme, flag) {
			t.Errorf("README still mentions %s", flag)
		}
	}
	for _, want := range []string{"agora-catalog-migrations", "audit trail unavailable", "missing scope"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README does not mention %q", want)
		}
	}
}
