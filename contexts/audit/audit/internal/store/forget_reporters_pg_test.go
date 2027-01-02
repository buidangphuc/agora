package store_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/audit"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/store"
)

func TestTheReporterLeavesTheTrailAfterTheTerm(t *testing.T) {
	repo := store.NewPostgres(migratedPool(t))
	ctx := context.Background()
	written, err := repo.Append(ctx, audit.Event{
		ActorID: "staff", Action: "report.resolve", TargetType: "report", TargetID: "rp",
		Metadata: map[string]string{"about_user_ids": "S", "erasure_reporter_id": "R", "resolution_note": "removed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := repo.ForgetReporters(ctx, written.CreatedAt); err != nil || n != 0 {
		t.Fatalf("inside the term: %d, %v, want 0", n, err)
	}
	if n, err := repo.ForgetReporters(ctx, written.CreatedAt.Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("after the term: %d, %v, want 1", n, err)
	}
	if n, err := repo.ForgetReporters(ctx, written.CreatedAt.Add(time.Second)); err != nil || n != 0 {
		t.Fatalf("second run: %d, %v, want 0", n, err)
	}
	got, _, err := repo.Query(ctx, audit.Filter{TargetID: "rp"})
	want := map[string]string{"about_user_ids": "S", "resolution_note": "removed"}
	if err != nil || len(got) != 1 || !maps.Equal(got[0].Metadata, want) {
		t.Fatalf("events = %+v, %v, want metadata %v", got, err, want)
	}
}
