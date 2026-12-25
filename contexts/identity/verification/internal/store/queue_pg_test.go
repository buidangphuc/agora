package store_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

func TestLatestStatusesOfSeveralUsers_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	for _, s := range []struct {
		id, user string
		status   store.Status
		at       time.Time
	}{
		{"kyc_1", "u-verified", store.StatusVerified, t0.Add(time.Hour)},
		{"kyc_2", "u-verified", store.StatusRejected, t0},
		{"kyc_3", "u-pending", store.StatusVerified, t0},
		{"kyc_4", "u-pending", store.StatusPending, t0.Add(time.Hour)},
		{"kyc_5", "u-not-asked", store.StatusVerified, t0},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, created_at)
			VALUES ($1, $2, 'national_id', 'ref', $3, $4)`, s.id, s.user, string(s.status), s.at); err != nil {
			t.Fatal(err)
		}
	}

	got, err := store.NewPostgresKycRepo(pool).LatestStatuses(ctx, []string{"u-verified", "u-pending", "u-none"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]store.Status{"u-verified": store.StatusVerified, "u-pending": store.StatusPending}
	if !maps.Equal(got, want) {
		t.Fatalf("latest statuses = %v, want %v", got, want)
	}
}

func TestListSubmissionsCarriesTheRejectReason_Postgres(t *testing.T) {
	ctx := context.Background()
	repo := store.NewPostgresKycRepo(migratedPool(t))
	for id, user := range map[string]string{"kyc_rejected": "u-1", "kyc_pending": "u-2"} {
		if _, err := repo.Create(ctx, pending(id, user)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.ReviewWithReason(ctx, "kyc_rejected", store.StatusRejected, "document_expired", t0); err != nil {
		t.Fatal(err)
	}

	subs, err := repo.ListSubmissions(ctx, store.ListFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range subs {
		got[s.ID] = s.ReasonCode
	}
	want := map[string]string{"kyc_rejected": "document_expired", "kyc_pending": ""}
	if !maps.Equal(got, want) {
		t.Fatalf("reason codes = %v, want %v", got, want)
	}
}
