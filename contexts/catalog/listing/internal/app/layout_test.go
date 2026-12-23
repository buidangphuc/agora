package app_test

import (
	"os"
	"path/filepath"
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

func TestLegacyPackagesRemoved(t *testing.T) {
	internalDir := filepath.Join(serviceRoot(t), "internal")

	gone := []string{
		"bootstrap", "grpcserver", "interceptor", "observability", "handler",
		"service", "repository", "consumer", "upstream", "storage",
	}
	for _, name := range gone {
		if _, err := os.Stat(filepath.Join(internalDir, name)); !os.IsNotExist(err) {
			t.Errorf("internal/%s must not exist (stat err: %v)", name, err)
		}
	}

	present := []string{"app", "config", "rpc", "listing", "store", "events", "objects", "screen", "audit"}
	for _, name := range present {
		info, err := os.Stat(filepath.Join(internalDir, name))
		if err != nil || !info.IsDir() {
			t.Errorf("internal/%s must exist as a directory (err: %v)", name, err)
		}
	}
}
