package app_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/app"
)

func TestAFailedMigrationNeverShowsTheDatabasePassword(t *testing.T) {
	const password = "not-for-the-job-log"
	for name, tc := range map[string]struct {
		scheme, host, named string
	}{
		"postgres scheme":   {"postgres", "127.0.0.1:1", "127.0.0.1:1"},
		"postgresql scheme": {"postgresql", "127.0.0.1:1", "127.0.0.1:1"},
		"malformed address": {"postgres", "127.0.0.1:port", "migrate "},
	} {
		t.Run(name, func(t *testing.T) {
			target := url.URL{Scheme: tc.scheme, User: url.UserPassword("svc", password), Host: tc.host, Path: "/db", RawQuery: "sslmode=disable"}
			migrateEnv(t, target.String())
			err := app.Migrate(context.Background())
			if err == nil {
				t.Fatal("Migrate returned nil")
			}
			if !strings.Contains(err.Error(), tc.named) {
				t.Errorf("error does not contain %q", tc.named)
			}
			if strings.Contains(err.Error(), password) {
				t.Error("error contains the database password")
			}
		})
	}
}
