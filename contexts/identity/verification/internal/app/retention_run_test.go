package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestRunSweepsRejectedDocumentsAfterRetention(t *testing.T) {
	ctx := t.Context()
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(ctx, url, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	for user, days := range map[string]int{"u-old": 91, "u-recent": 89} {
		for _, q := range []string{
			`INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, reviewed_at) VALUES ('s-' || $1::text, $1, 'national_id', 'kyc/' || $1 || '/a', 'REJECTED', now() - $2 * interval '1 day')`,
			`INSERT INTO kyc_documents (submission_id, doc_index, object_key, content_type, size_bytes) SELECT 's-' || $1::text, 0, 'kyc/' || $1 || '/a', 'image/jpeg', $2::int`,
		} {
			if _, err := db.Exec(ctx, q, user, days); err != nil {
				t.Fatalf("seed %s: %v", user, err)
			}
		}
	}

	var mu sync.Mutex
	var calls []string
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(storage.Close)
	s := settings(t, testkit.FreePort(t), url)
	s.Storage.Endpoint = strings.TrimPrefix(storage.URL, "http://")
	waitServing(t, startApp(t, s))

	deleted := func(user string) (done bool) {
		if err := db.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM kyc_documents WHERE object_key = 'kyc/' || $1 || '/a'`, user).Scan(&done); err != nil {
			t.Fatal(err)
		}
		return done
	}
	testkit.Eventually(t, 15*time.Second, func() bool { return deleted("u-old") })
	if deleted("u-recent") {
		t.Error("a document rejected 89 days ago is marked deleted")
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"DELETE /kyc/kyc/u-old/a"}; !slices.Equal(calls, want) {
		t.Errorf("storage calls = %v, want %v", calls, want)
	}
}
