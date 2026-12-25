package store_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestSubmitStoresTheETagOfEachDocument(t *testing.T) {
	ctx := context.Background()
	repo := store.NewPostgresKycRepo(migratedPool(t))
	seed(ctx, t, repo, "u-1", "kyc/u-1/a", "kyc/u-1/b")

	_, err := repo.SubmitWithDocuments(ctx, submission("kyc_1"), []string{"kyc/u-1/b", "kyc/u-1/a"}, t0, func(gs []store.Grant) error {
		for i := range gs {
			gs[i].ETag = "etag of " + gs[i].ObjectKey
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	docs, err := repo.ListDocuments(ctx, "kyc_1")
	if err != nil || len(docs) != 2 {
		t.Fatalf("ListDocuments = %+v, %v, want 2 documents", docs, err)
	}
	for _, d := range docs {
		if want := "etag of " + d.ObjectKey; d.ETag != want {
			t.Errorf("document %d has ETag %q, want %q", d.Index, d.ETag, want)
		}
	}
}

func TestDocumentETagMigrationGoesDownAndUpWithStoredDocuments(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	repo := store.NewPostgresKycRepo(pool)
	seed(ctx, t, repo, "u-1", "kyc/u-1/a")
	if _, err := repo.SubmitWithDocuments(ctx, submission("kyc_1"), []string{"kyc/u-1/a"}, t0, okVerify); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		file string
		want bool
	}{{"0002_document_etag.down.sql", false}, {"0002_document_etag.up.sql", true}} {
		sql, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), step.file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", step.file, err)
		}
		var has bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'kyc_documents' AND column_name = 'etag')`).Scan(&has); err != nil {
			t.Fatal(err)
		}
		if has != step.want {
			t.Fatalf("%s: column etag exists = %v, want %v", step.file, has, step.want)
		}
	}
	docs, err := repo.ListDocuments(ctx, "kyc_1")
	if err != nil || len(docs) != 1 || docs[0].ETag != "" {
		t.Fatalf("documents = %+v, %v, want the earlier document with an empty ETag", docs, err)
	}
}
