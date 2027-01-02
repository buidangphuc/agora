package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const testKey = "0f8fad5b-d9cb-469f-a165-70867728950e.jpg"

func codesOf[E enumtext.Enum](names map[int32]string) []string {
	var out []string
	for n := range names {
		if n != 0 {
			out = append(out, strings.ToUpper(enumtext.Of(E(n))))
		}
	}
	slices.Sort(out)
	return out
}

func checkViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}

func TestTheTablesRefuseWhatTheServiceRefuses(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	review := `INSERT INTO reviews (id, listing_id, user_id, rating, comment, media_urls, hide_reason, hide_reason_code) VALUES (gen_random_uuid()::text, 'l', 'u', 5, $1, $2, $3, $4)`
	dispute := `INSERT INTO disputes (id, order_id, claimant_id, defendant_id, return_id, award_limit, status, reason_code, reason, evidence_urls, resolution) VALUES (gen_random_uuid()::text, 'o', 'b', 's', gen_random_uuid()::text, 1, 'OPEN', $1, $2, $3, $4)`
	report := `INSERT INTO reports (id, target_type, target_id, reason_code, note, reporter_id, status, resolution_note) VALUES (gen_random_uuid()::text, $1, 'l', 'scam', $2, gen_random_uuid()::text, $3, $4)`
	long := func(n int) string { return strings.Repeat("é", n) }
	six := []string{testKey, testKey, testKey, testKey, testKey, testKey}
	url := []string{"https://x.test/a.jpg"}

	for _, code := range codesOf[engagementv1.HideReviewReason](engagementv1.HideReviewReason_name) {
		if _, err := pool.Exec(ctx, review, "", []string{}, "", code); err != nil {
			t.Errorf("hide code %s: %v", code, err)
		}
	}
	for _, code := range codesOf[engagementv1.DisputeReason](engagementv1.DisputeReason_name) {
		if _, err := pool.Exec(ctx, dispute, code, "", []string{testKey}, ""); err != nil {
			t.Errorf("dispute code %s: %v", code, err)
		}
	}
	if _, err := pool.Exec(ctx, review, long(2000), []string{testKey}, long(500), ""); err != nil {
		t.Fatalf("a review at its limits: %v", err)
	}

	for name, args := range map[string][]any{
		"comment":      {review, long(2001), []string{}, "", ""},
		"six pictures": {review, "", six, "", ""},
		"picture url":  {review, "", url, "", ""},
		"hide note":    {review, "", []string{}, long(501), ""},
		"hide code":    {review, "", []string{}, "", "NOPE"},
		"dispute code": {dispute, "NOPE", "", []string{}, ""},
		"dispute none": {dispute, "", "", []string{}, ""},
		"words":        {dispute, "OTHER", long(1001), []string{}, ""},
		"six evidence": {dispute, "OTHER", "x", six, ""},
		"evidence url": {dispute, "OTHER", "x", url, ""},
		"resolution":   {dispute, "OTHER", "x", []string{}, long(1001)},
		"target type":  {report, "NOPE", "", "OPEN", ""},
		"status":       {report, "LISTING", "", "NOPE", ""},
		"report note":  {report, "LISTING", long(501), "OPEN", ""},
		"close note":   {report, "LISTING", "", "OPEN", long(501)},
		"question":     {`INSERT INTO product_questions (id, listing_id, user_id, question_text) VALUES ('q', 'l', 'u', $1)`, long(1001)},
		"collection":   {`INSERT INTO collections (id, user_id, name) VALUES ('c', 'u', $1)`, long(81)},
	} {
		if _, err := pool.Exec(ctx, args[0].(string), args[1:]...); !checkViolation(err) {
			t.Errorf("%s: %v, want a check violation", name, err)
		}
	}
}

func TestTheLimitsMigrationCleansStoredRows(t *testing.T) {
	db := testkit.EmptyDB(t)
	pool := openPool(t, db.Owner)
	ctx := context.Background()
	apply := func(p *pgxpool.Pool, name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	apply(pool, "0001_init.up.sql")
	apply(pool, "0002_dispute_awards.up.sql")
	long := strings.Repeat("é", 2500)
	for _, q := range []string{
		`INSERT INTO reviews (id, listing_id, user_id, rating, comment, media_urls, hidden_at, hide_reason) VALUES ('r', 'l', 'u', 5, $1, ARRAY['https://x.test/a.jpg', '` + testKey + `'], now(), $1)`,
		`INSERT INTO disputes (id, order_id, claimant_id, defendant_id, return_id, award_limit, reason, evidence_urls, resolution) VALUES ('d', 'o', 'b', 's', 'rt', 1, $1, ARRAY['https://x.test/a.jpg'], $1)`,
		`INSERT INTO product_questions (id, listing_id, user_id, question_text) VALUES ('q', 'l', 'u', $1)`,
		`INSERT INTO product_answers (id, question_id, user_id, answer_text) VALUES ('a', 'q', 'u', $1)`,
		`INSERT INTO collections (id, user_id, name) VALUES ('c', 'u', left($1, 100))`,
		`INSERT INTO reports (id, target_type, target_id, reason_code, note, reporter_id, resolution_note) VALUES ('p', 'LISTING', 'l', 'other', $1, 'u', $1)`,
	} {
		if _, err := pool.Exec(ctx, q, long); err != nil {
			t.Fatal(err)
		}
	}
	apply(pool, "0003_codes_and_limits.up.sql")

	var media, evidence []string
	var hideCode, disputeCode string
	if err := pool.QueryRow(ctx, `SELECT media_urls, hide_reason_code FROM reviews`).Scan(&media, &hideCode); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT evidence_urls, reason_code FROM disputes`).Scan(&evidence, &disputeCode); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(media, []string{testKey}) || len(evidence) != 0 || hideCode != "OTHER" || disputeCode != "OTHER" {
		t.Errorf("media %v evidence %v hide %q dispute %q", media, evidence, hideCode, disputeCode)
	}
	apply(pool, "0003_codes_and_limits.down.sql")
}
