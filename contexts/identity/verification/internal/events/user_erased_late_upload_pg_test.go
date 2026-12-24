package events_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/retention"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

func TestDocumentUploadedAfterErasureWithAStillValidURLIsSwept(t *testing.T) {
	const key = "kyc/u-1/late"
	for name, submitted := range map[string]bool{"never submitted": false, "submitted before the erasure": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := migratedPool(t)
			objs := objects.NewFake()
			repo := store.NewPostgresKycRepo(pool)
			issued := time.Now().UTC()
			expires := issued.Add(15 * time.Minute)
			if err := repo.CreateGrant(ctx, &store.Grant{
				ObjectKey: key, UserID: "u-1", ContentType: "image/jpeg", SizeBytes: 100, IssuedAt: issued, ExpiresAt: expires,
			}, 10, issued); err != nil {
				t.Fatalf("CreateGrant: %v", err)
			}
			submit := func(id string) error {
				_, err := repo.SubmitWithDocuments(ctx, &store.Submission{ID: id, UserID: "u-1", DocType: "national_id", Status: store.StatusPending}, []string{key}, issued, nil)
				return err
			}
			if submitted {
				if err := submit("kyc_before"); err != nil {
					t.Fatalf("submit: %v", err)
				}
			}

			for delivery := range 2 {
				if err := newConsumer(pool, objs).Handle(ctx, erased(t, "e-1", "u-1")); err != nil {
					t.Fatalf("delivery %d: %v", delivery+1, err)
				}
			}
			objs.Put(key, "image/jpeg", 100)
			if err := submit("kyc_after"); err == nil {
				t.Error("a grant of the erased user was accepted by a submission")
			}

			sweeper := retention.NewSweeper(pool, objs, retention.Config{Retention: 90 * 24 * time.Hour}, slog.New(slog.DiscardHandler))
			if _, err := sweeper.SweepOnce(ctx, expires.Add(2*time.Hour)); err != nil {
				t.Fatalf("SweepOnce: %v", err)
			}
			if objs.Has(key) {
				t.Error("the identity document of an erased user is still in storage after the URL expired and a sweep ran")
			}
			var rows int
			if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM kyc_submissions) + (SELECT count(*) FROM kyc_documents) + (SELECT count(*) FROM kyc_upload_grants)`).Scan(&rows); err != nil {
				t.Fatalf("count rows: %v", err)
			}
			if rows != 0 {
				t.Errorf("rows left after the sweep = %d, want 0", rows)
			}
		})
	}
}
