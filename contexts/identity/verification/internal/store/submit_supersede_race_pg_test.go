package store_test

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/retention"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

func TestConcurrentSubmitsOfOneUserLeaveOneCurrentSubmission(t *testing.T) {
	const submits = 3
	ctx := context.Background()
	pool := migratedPool(t)
	repo := store.NewPostgresKycRepo(pool)
	objs := objects.NewFake()
	keys := make([]string, submits)
	for i := range keys {
		keys[i] = fmt.Sprintf("kyc/u-1/%d", i)
		objs.Put(keys[i], "image/jpeg", 100)
	}
	seed(ctx, t, repo, "u-1", keys...)

	var verifying atomic.Int32
	release := make(chan struct{})
	done := make(chan error, submits)
	for i, key := range keys {
		go func() {
			_, err := repo.SubmitWithDocuments(ctx, &store.Submission{ID: fmt.Sprintf("kyc_%d", i), UserID: "u-1", DocType: "national_id", Status: store.StatusPending},
				[]string{key}, t0, func([]store.Grant) error {
					verifying.Add(1)
					<-release
					return nil
				})
			done <- err
		}()
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		var waiting int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND datname = current_database() AND pid <> pg_backend_pid()`).Scan(&waiting); err != nil {
			t.Fatalf("poll locks: %v", err)
		}
		if int(verifying.Load())+waiting == submits {
			break
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("the submits never overlapped")
		}
	}
	close(release)
	for range submits {
		if err := <-done; err != nil {
			t.Fatalf("submit: %v", err)
		}
	}

	var current int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM kyc_submissions WHERE user_id = 'u-1' AND superseded_at IS NULL`).Scan(&current); err != nil {
		t.Fatalf("count current: %v", err)
	}
	if current != 1 {
		t.Errorf("current submissions after %d concurrent submits = %d, want 1", submits, current)
	}

	sweeper := retention.NewSweeper(pool, objs, retention.Config{Retention: 90 * 24 * time.Hour}, slog.New(slog.DiscardHandler))
	if _, err := sweeper.SweepOnce(ctx, t0.Add(91*24*time.Hour)); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	kept := 0
	for _, key := range keys {
		if objs.Has(key) {
			kept++
		}
	}
	if kept != 1 {
		t.Errorf("documents kept 91 days later = %d, want only the current one", kept)
	}
}

func TestTheSubmissionThatFinishesLastIsTheLatestAndTheCurrentOne(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	repo := store.NewPostgresKycRepo(pool)
	seed(ctx, t, repo, "u-1", "kyc/u-1/slow", "kyc/u-1/fast")

	if _, err := repo.SubmitWithDocuments(ctx, submission("kyc_slow"), []string{"kyc/u-1/slow"}, t0, func([]store.Grant) error {
		_, err := repo.SubmitWithDocuments(ctx, submission("kyc_fast"), []string{"kyc/u-1/fast"}, t0, okVerify)
		return err
	}); err != nil {
		t.Fatalf("submit: %v", err)
	}

	latest, err := repo.GetLatestByUser(ctx, "u-1")
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	if latest.ID != "kyc_slow" || latest.SupersededAt != nil {
		t.Errorf("latest submission = %s (superseded %t), want kyc_slow, which is the current one", latest.ID, latest.SupersededAt != nil)
	}
}
