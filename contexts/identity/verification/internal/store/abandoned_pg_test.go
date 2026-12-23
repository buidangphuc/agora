package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

func TestDeleteAbandonedGrantSkipsUsed(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	repo := store.NewPostgresKycRepo(pool)
	seed(ctx, t, repo, "u-1", "kyc/u-1/open", "kyc/u-1/used")
	now := t0.Add(3 * time.Hour)
	if _, err := pool.Exec(ctx, `UPDATE kyc_upload_grants SET used_at = $1 WHERE object_key = 'kyc/u-1/used'`, t0); err != nil {
		t.Fatal(err)
	}

	listed, err := repo.ListAbandonedGrants(ctx, now.Add(-time.Hour), "", 10)
	if err != nil {
		t.Fatalf("ListAbandonedGrants: %v", err)
	}
	if len(listed) != 1 || listed[0].ObjectKey != "kyc/u-1/open" {
		t.Fatalf("listed = %+v, want only the unused grant", listed)
	}

	if deleted, err := repo.DeleteAbandonedGrant(ctx, "kyc/u-1/used"); err != nil || deleted {
		t.Fatalf("DeleteAbandonedGrant(used) = %v, %v; want false, nil", deleted, err)
	}
	if _, err := repo.GetGrant(ctx, "kyc/u-1/used"); err != nil {
		t.Fatalf("used grant was deleted: %v", err)
	}
	if deleted, err := repo.DeleteAbandonedGrant(ctx, "kyc/u-1/open"); err != nil || !deleted {
		t.Fatalf("DeleteAbandonedGrant(open) = %v, %v; want true, nil", deleted, err)
	}
	if _, err := repo.GetGrant(ctx, "kyc/u-1/open"); err == nil {
		t.Fatal("unused grant still exists")
	}
}
