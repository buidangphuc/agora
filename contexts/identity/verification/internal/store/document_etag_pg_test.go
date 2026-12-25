package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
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
