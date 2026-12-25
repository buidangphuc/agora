package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheServiceDeletesExpiredShareLinks(t *testing.T) {
	url := migratedSchema(t)
	db, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(context.Background()) }()
	if _, err := db.Exec(t.Context(), `INSERT INTO share_links (short_code, target_type, target_id, last_used_at) VALUES
		('expired', 'listing', 'l1', now() - interval '181 days'), ('current', 'listing', 'l2', now() - interval '179 days')`); err != nil {
		t.Fatal(err)
	}
	startApp(t, settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}))
	testkit.Eventually(t, 30*time.Second, func() bool {
		var left []string
		if err := db.QueryRow(t.Context(), `SELECT array_agg(short_code) FROM share_links`).Scan(&left); err != nil {
			t.Fatal(err)
		}
		return len(left) == 1 && left[0] == "current"
	})
}
