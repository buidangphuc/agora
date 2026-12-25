package store_test

import (
	"io/fs"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func readMigration(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(store.Migrations(), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
