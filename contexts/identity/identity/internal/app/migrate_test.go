package app

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestRunDoesNotMigrate(t *testing.T) {
	// scenario: The service never migrates at boot
	url := testkit.EmptyDB(t).Owner
	r := start(t, newSettings(t, url, deadBroker))
	waitLive(t, r.conn, r.done)
	r.stop(t)

	if n := queryInt(t, url, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'`); n != 0 {
		t.Errorf("%d tables exist after boot; the service must not migrate", n)
	}
	if n := queryInt(t, url, `SELECT count(*) FROM schema_migrations`); n != 0 {
		t.Errorf("schema_migrations holds %d rows after boot, want none", n)
	}
}
