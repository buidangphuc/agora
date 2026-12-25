package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func readMigration(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
