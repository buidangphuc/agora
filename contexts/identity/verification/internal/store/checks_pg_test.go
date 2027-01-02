package store_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestUploadChecksFollowTheService(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	want := verification.ContentTypes()
	slices.Sort(want)
	for _, constraint := range []string{"kyc_upload_grants_content_type_check", "kyc_documents_content_type_check"} {
		var def string
		if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, constraint).Scan(&def); err != nil {
			t.Fatalf("%s: %v", constraint, err)
		}
		var got []string
		for _, m := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(def, -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", constraint, got, want)
		}
	}
	run := func(name string) {
		sql, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	run("0002_upload_checks.down.sql")
	for _, q := range []string{
		`INSERT INTO kyc_upload_grants (object_key, user_id, content_type, size_bytes, issued_at, expires_at) VALUES
			('ok', 'u', 'image/png', 5242880, now(), now()), ('text', 'u', 'text/plain', 1, now(), now()), ('big', 'u', 'image/png', 5242881, now(), now())`,
		`INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref) VALUES ('s', 'u', 'passport', 'ok')`,
		`INSERT INTO kyc_documents (submission_id, doc_index, object_key, content_type, size_bytes) VALUES ('s', 0, 'ok', 'image/png', 1), ('s', 1, 'text', 'text/plain', 1)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	run("0002_upload_checks.up.sql")
	var grants, documents int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM kyc_upload_grants), (SELECT count(*) FROM kyc_documents)`).Scan(&grants, &documents); err != nil {
		t.Fatal(err)
	}
	if grants != 1 || documents != 1 {
		t.Errorf("grants = %d documents = %d, want 1 and 1", grants, documents)
	}
	if _, err := pool.Exec(ctx, `UPDATE kyc_upload_grants SET size_bytes = 0`); err == nil {
		t.Error("an empty file was accepted")
	}
}
