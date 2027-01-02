package engagement_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheNoteOfATakenDownListingStaysTiedToItsSeller(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, err := pgxpool.New(ctx, db.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	facts, err := outbox.NewStore(pool, "engagement_outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	repo := store.NewPostgresRepository(pool, facts)
	reports := store.NewPostgresReportRepository(pool)
	audit := &rptAudit{log: &rptLog{}}
	svc := engagement.NewReportService(reports, auditx.NewGate(audit, nil), nil)

	listing := uuid.NewString()
	if err := repo.UpsertSellerListing(ctx, "seller-1", listing, time.Now()); err != nil {
		t.Fatal(err)
	}
	report, err := svc.CreateReport(ctx, "reporter-1", listing, "scam", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RemoveSellerListing(ctx, listing, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveReport(ctx, "adm-1", report.ID, store.ReportStatusActioned, "about the seller"); err != nil {
		t.Fatal(err)
	}
	if got := audit.events()[0].Metadata["about_user_ids"]; got != "seller-1" {
		t.Errorf("about_user_ids = %q, want seller-1", got)
	}
	if _, err := repo.Erase(ctx, "seller-1"); err != nil {
		t.Fatal(err)
	}
	got, err := reports.GetReport(ctx, report.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ResolutionNote != "" {
		t.Errorf("resolution note after the erasure = %q, want empty", got.ResolutionNote)
	}
}
