package app_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func count(t *testing.T, url, from string) int {
	t.Helper()
	var n int
	if err := dial(t, url).QueryRow(t.Context(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", from, err)
	}
	return n
}

func assertNotMigrated(t *testing.T, url string) {
	t.Helper()
	if n := count(t, url, "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'"); n != 0 {
		t.Errorf("%d tables exist after boot; the service must not migrate", n)
	}
	if n := count(t, url, "schema_migrations"); n != 0 {
		t.Errorf("schema_migrations holds %d rows after boot, want none", n)
	}
}

func TestRunDoesNotMigrate(t *testing.T) {
	// scenario: Domain SDK: Boot does not migrate
	url := testkit.EmptyDB(t).Owner
	r := start(t, domainSettings(testkit.FreePort(t), url, deadBroker))
	waitServing(t, r)
	assertNotMigrated(t, url)
}

func TestBootBinaryDoesNotMigrate(t *testing.T) {
	// scenario: Domain SDK: Boot does not migrate
	bin := buildServer(t)
	url := testkit.EmptyDB(t).Owner
	bootBinary(t, bin, "DATABASE_URL="+url)
	assertNotMigrated(t, url)
}
