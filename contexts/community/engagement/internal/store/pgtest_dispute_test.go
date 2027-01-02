package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

const disputeChangedType = "platform.engagement.v1.DisputeChanged"

func disputeRow(id, order, returnID string, st store.DisputeStatus, at time.Time) store.Dispute {
	return store.Dispute{
		ReasonCode: "OTHER",
		ID:         id, OrderID: order, ClaimantID: "buyer-1", DefendantID: "seller-1",
		Reason: "not as described", ReturnID: returnID, Status: st, CreatedAt: at, UpdatedAt: at,
	}
}

func disputeFactPayloads(t *testing.T, pool *pgxpool.Pool) []*engagementv1.DisputeChanged {
	t.Helper()
	var out []*engagementv1.DisputeChanged
	for _, f := range factsOfType(t, pool, disputeChangedType) {
		var m engagementv1.DisputeChanged
		if err := proto.Unmarshal(f.env.GetPayload(), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, &m)
	}
	return out
}

func disputeCount(t *testing.T, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM disputes WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Scenario: Dispute escalation: Concurrent creates leave one dispute
func TestCreateDisputeUniqueOpenPerReturnConcurrent(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = repo.CreateDispute(ctx, store.Dispute{ReasonCode: "OTHER", OrderID: "o-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "x", ReturnID: "r-1"})
		}()
	}
	close(start)
	wg.Wait()

	ok, dup := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, store.ErrOpenDisputeExists):
			dup++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 || dup != 4 {
		t.Fatalf("ok=%d duplicate=%d, want 1 and 4", ok, dup)
	}
	if n := disputeCount(t, pool, `return_id=$1`, "r-1"); n != 1 {
		t.Fatalf("dispute rows for r-1 = %d, want 1", n)
	}
	if n := len(disputeFactPayloads(t, pool)); n != 1 {
		t.Fatalf("DisputeChanged rows = %d, want 1", n)
	}
}

// Scenario: Dispute escalation: Second dispute on the same return is refused while one is open
func TestCreateDisputeRefusedWhileOpenOrInvestigating(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	in := store.Dispute{ReasonCode: "OTHER", OrderID: "o-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "x", ReturnID: "r-1"}
	d, err := repo.CreateDispute(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateDispute(ctx, in); !errors.Is(err, store.ErrOpenDisputeExists) {
		t.Fatalf("OPEN duplicate err=%v, want ErrOpenDisputeExists", err)
	}
	d.Status = store.DisputeStatusInvestigating
	if _, err := repo.UpdateDispute(ctx, d, store.DisputeStatusOpen, "admin-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateDispute(ctx, in); !errors.Is(err, store.ErrOpenDisputeExists) {
		t.Fatalf("INVESTIGATING duplicate err=%v, want ErrOpenDisputeExists", err)
	}
	if n := disputeCount(t, pool, `return_id=$1`, "r-1"); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// Scenario: Dispute escalation: A closed dispute lets the return be escalated again
func TestCreateDisputeAfterClosedDisputeOnReturn(t *testing.T) {
	for _, closed := range []store.DisputeStatus{store.DisputeStatusRejected, store.DisputeStatusResolved} {
		t.Run(string(closed), func(t *testing.T) {
			pool := testPool(t)
			repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
			ctx := callerCtx()
			in := store.Dispute{ReasonCode: "OTHER", OrderID: "o-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "x", ReturnID: "r-1"}
			d, err := repo.CreateDispute(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			d.Status = closed
			if _, err := repo.UpdateDispute(ctx, d, store.DisputeStatusOpen, "admin-1"); err != nil {
				t.Fatal(err)
			}
			again, err := repo.CreateDispute(ctx, in)
			if err != nil {
				t.Fatalf("create after %s: %v", closed, err)
			}
			if again.Status != store.DisputeStatusOpen || again.ID == d.ID {
				t.Fatalf("new dispute = %+v", again)
			}
			if n := disputeCount(t, pool, `return_id=$1`, "r-1"); n != 2 {
				t.Fatalf("rows for r-1 = %d, want 2", n)
			}
		})
	}
}

// Scenario: Dispute escalation: GetDispute shows the link and the ruling (storage round trip)
func TestDisputeReturnIDAndRulingRoundTrip(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	d, err := repo.CreateDispute(ctx, store.Dispute{ReasonCode: "OTHER", OrderID: "o-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "x", ReturnID: "r-9", Status: store.DisputeStatusInvestigating})
	if err != nil {
		t.Fatal(err)
	}
	d.Status = store.DisputeStatusResolved
	d.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR
	d.Resolution = "item matches listing"
	if _, err := repo.UpdateDispute(ctx, d, store.DisputeStatusInvestigating, "admin-1"); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetDispute(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ReturnID != "r-9" || got.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR ||
		got.Status != store.DisputeStatusResolved || got.Resolution != "item matches listing" {
		t.Fatalf("stored = %+v", got)
	}
}

func seedInvestigating(t *testing.T, repo *store.PostgresDisputeRepository) store.Dispute {
	t.Helper()
	d, err := repo.CreateDispute(callerCtx(), store.Dispute{ReasonCode: "OTHER", OrderID: "o-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "x", ReturnID: "r-1", Status: store.DisputeStatusInvestigating, AwardLimit: 500})
	if err != nil {
		t.Fatal(err)
	}
	d.Status = store.DisputeStatusResolved
	d.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR
	d.AwardedValue = d.AwardLimit
	d.Resolution = "refund"
	return d
}

// Scenario: Dispute escalation: Concurrent resolutions apply once
func TestResolveDisputeCompareAndSetOnce(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	d := seedInvestigating(t, repo)

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1")
		}()
	}
	close(start)
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("successful resolutions = %d (errs %v), want 1", wins, errs)
	}
	facts := disputeFactPayloads(t, pool)
	if len(facts) != 2 || facts[1].GetDisputeId() != d.ID || facts[1].GetReturnId() != "r-1" ||
		facts[1].GetRuling() != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR {
		t.Fatalf("DisputeChanged rows = %v, want the opening and one ruling for %s", facts, d.ID)
	}
	got, _ := repo.GetDispute(callerCtx(), d.ID)
	if got.Status != store.DisputeStatusResolved || got.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR {
		t.Fatalf("stored = %+v", got)
	}
}

// Scenario: Dispute escalation: Closed dispute stays closed
func TestARulingWithAStalePreviousStatusWritesNothing(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	d := seedInvestigating(t, repo)
	if _, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1"); err != nil {
		t.Fatal(err)
	}
	d.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR
	d.AwardedValue = 0
	d.Resolution = "changed my mind"
	if _, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1"); err == nil {
		t.Fatal("second resolution on a closed dispute succeeded, want error")
	}
	if n := len(disputeFactPayloads(t, pool)); n != 2 {
		t.Fatalf("DisputeChanged rows = %d, want 2", n)
	}
	got, _ := repo.GetDispute(callerCtx(), d.ID)
	if got.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR || got.Resolution != "refund" {
		t.Fatalf("closed dispute was modified: %+v", got)
	}
}

// Scenario: Dispute escalation: A failed update leaves no event
func TestResolveDisputeUpdateFailureWritesNoFact(t *testing.T) {
	pool, owner := testPools(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := context.Background()
	d := seedInvestigating(t, repo)

	if _, err := owner.Exec(ctx, `
CREATE FUNCTION fail_dispute_update() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'injected update failure'; END $$ LANGUAGE plpgsql;
CREATE TRIGGER fail_dispute_update BEFORE UPDATE ON disputes FOR EACH ROW EXECUTE FUNCTION fail_dispute_update()`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1"); err == nil {
		t.Fatal("UpdateDispute succeeded despite failing update")
	}
	if n := len(disputeFactPayloads(t, pool)); n != 1 {
		t.Fatalf("DisputeChanged rows after failed update = %d, want 1", n)
	}
	if got, _ := repo.GetDispute(callerCtx(), d.ID); got.Status != store.DisputeStatusInvestigating {
		t.Fatalf("status after failed update = %s, want INVESTIGATING", got.Status)
	}

	if _, err := owner.Exec(ctx, `DROP TRIGGER fail_dispute_update ON disputes`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1"); err != nil {
		t.Fatalf("retry on healthy store: %v", err)
	}
	if n := len(disputeFactPayloads(t, pool)); n != 2 {
		t.Fatalf("DisputeChanged rows after retry = %d, want 2", n)
	}
}

func seedForList(t *testing.T, repo *store.PostgresDisputeRepository, n int, st func(i int) store.DisputeStatus, at func(i int) time.Time) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := repo.CreateDispute(callerCtx(), disputeRow(fmt.Sprintf("d-%03d", i), "o-1", fmt.Sprintf("r-%03d", i), st(i), at(i))); err != nil {
			t.Fatal(err)
		}
	}
}

var listBase = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// Scenario: Dispute escalation: Admin lists open disputes oldest first
func TestListDisputesByStatusOldestFirst(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	rows := []struct {
		id string
		st store.DisputeStatus
		at int
	}{
		{"d-c", store.DisputeStatusOpen, 30},
		{"d-x", store.DisputeStatusResolved, 10},
		{"d-a", store.DisputeStatusOpen, 10},
		{"d-y", store.DisputeStatusResolved, 20},
		{"d-b", store.DisputeStatusOpen, 20},
	}
	for _, r := range rows {
		if _, err := repo.CreateDispute(ctx, disputeRow(r.id, "o-"+r.id, "r-"+r.id, r.st, listBase.Add(time.Duration(r.at)*time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	got, next, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != "d-a" || got[1].ID != "d-b" || got[2].ID != "d-c" || next != "" {
		t.Fatalf("OPEN list = %v next=%q, want d-a,d-b,d-c and no cursor", ids(got), next)
	}
	all, _, err := repo.ListByStatus(ctx, "", 20, "")
	if err != nil || len(all) != 5 {
		t.Fatalf("unspecified status: len=%d err=%v, want 5", len(all), err)
	}
	for i := 1; i < len(all); i++ {
		if all[i].CreatedAt.Before(all[i-1].CreatedAt) {
			t.Fatalf("not oldest first: %v", ids(all))
		}
	}
	none, next, err := repo.ListByStatus(ctx, store.DisputeStatusRejected, 20, "")
	if err != nil || len(none) != 0 || next != "" {
		t.Fatalf("empty status: %v next=%q err=%v", ids(none), next, err)
	}
}

func ids(ds []store.Dispute) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.ID
	}
	return out
}

// Scenario: Dispute escalation: Pagination boundary
func TestListDisputesPagination(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	same := listBase
	seedForList(t, repo, 3, func(int) store.DisputeStatus { return store.DisputeStatusOpen }, func(int) time.Time { return same })

	p1, c1, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 2, "")
	if err != nil || len(p1) != 2 || c1 == "" {
		t.Fatalf("page1 len=%d cursor=%q err=%v, want 2 with cursor", len(p1), c1, err)
	}
	p2, c2, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 2, c1)
	if err != nil || len(p2) != 1 || c2 != "" {
		t.Fatalf("page2 len=%d cursor=%q err=%v, want 1 without cursor", len(p2), c2, err)
	}
	seen := map[string]bool{}
	for _, d := range append(p1, p2...) {
		if seen[d.ID] {
			t.Fatalf("dispute %s returned twice across pages", d.ID)
		}
		seen[d.ID] = true
	}
	if len(seen) != 3 {
		t.Fatalf("pages covered %d disputes, want 3", len(seen))
	}

	exact, c3, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 3, "")
	if err != nil || len(exact) != 3 || c3 != "" {
		t.Fatalf("page_size == total: len=%d cursor=%q err=%v, want 3 and no cursor", len(exact), c3, err)
	}
}

// Scenario: Dispute escalation: Pagination boundary (default and clamp)
func TestListDisputesPageSizeDefaultAndClamp(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	seedForList(t, repo, 105, func(int) store.DisputeStatus { return store.DisputeStatusOpen },
		func(i int) time.Time { return listBase.Add(time.Duration(i) * time.Second) })

	def, next, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 0, "")
	if err != nil || len(def) != 20 || next == "" {
		t.Fatalf("default page: len=%d cursor=%q err=%v, want 20 with cursor", len(def), next, err)
	}
	big, next, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 500, "")
	if err != nil || len(big) != 100 || next == "" {
		t.Fatalf("page_size 500: len=%d cursor=%q err=%v, want 100 with cursor", len(big), next, err)
	}
	rest, next, err := repo.ListByStatus(ctx, store.DisputeStatusOpen, 500, next)
	if err != nil || len(rest) != 5 || next != "" {
		t.Fatalf("rest: len=%d cursor=%q err=%v, want 5 without cursor", len(rest), next, err)
	}
}

// Scenario: Dispute escalation: Buyer and seller list the order's disputes newest first
func TestListDisputesByOrderNewestFirst(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	for i, o := range []string{"o-1", "o-2", "o-1", "o-1"} {
		if _, err := repo.CreateDispute(ctx, disputeRow(fmt.Sprintf("d-%d", i), o, fmt.Sprintf("r-%d", i), store.DisputeStatusOpen, listBase.Add(time.Duration(i)*time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.ListByOrder(ctx, "o-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != "d-3" || got[1].ID != "d-2" || got[2].ID != "d-0" {
		t.Fatalf("ListByOrder = %v, want d-3,d-2,d-0", ids(got))
	}
	empty, err := repo.ListByOrder(ctx, "o-none")
	if err != nil || len(empty) != 0 {
		t.Fatalf("order without disputes: %v err=%v", ids(empty), err)
	}
}

// Scenario: Dispute escalation: A stale investigating update does not reopen a resolved dispute
func TestUpdateDisputeGuardedOnStatus(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	d := seedInvestigating(t, repo)
	if _, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1"); err != nil {
		t.Fatal(err)
	}
	stale := d
	stale.Status = store.DisputeStatusInvestigating
	stale.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED
	stale.Resolution = "late note"
	if _, err := repo.UpdateDispute(callerCtx(), stale, store.DisputeStatusInvestigating, "admin-1"); !errors.Is(err, store.ErrDisputeNotInState) {
		t.Fatalf("stale update err = %v, want ErrDisputeNotInState", err)
	}
	got, err := repo.GetDispute(callerCtx(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.DisputeStatusResolved || got.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR || got.Resolution != "refund" {
		t.Fatalf("stored = %+v, want RESOLVED with ruling BUYER_FAVOUR and resolution refund", got)
	}
	if n := len(disputeFactPayloads(t, pool)); n != 2 {
		t.Fatalf("DisputeChanged rows = %d, want 2", n)
	}
}

// Scenario: Dispute escalation: A guarded note update applies when the status is unchanged
func TestUpdateDisputeAppliesWhenStatusMatches(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	d := seedInvestigating(t, repo)
	d.Status = store.DisputeStatusInvestigating
	d.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED
	d.AwardedValue = 0
	d.Resolution = "new note"
	updated, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusInvestigating, "admin-1")
	if err != nil {
		t.Fatalf("UpdateDispute: %v", err)
	}
	if updated.Status != store.DisputeStatusInvestigating || updated.Resolution != "new note" {
		t.Fatalf("updated = %+v", updated)
	}
	got, _ := repo.GetDispute(callerCtx(), d.ID)
	if got.Resolution != "new note" {
		t.Fatalf("stored resolution = %q, want new note", got.Resolution)
	}
	if updated.Version != d.Version || got.Version != d.Version {
		t.Fatalf("version = %d and %d, want %d", updated.Version, got.Version, d.Version)
	}
	if n := len(disputeFactPayloads(t, pool)); n != 1 {
		t.Fatalf("DisputeChanged rows = %d, want only the opening", n)
	}
}

// Scenario: Dispute escalation: Open dispute can be rejected as spam
func TestRejectingAnOpenDisputeNamesWhereItCameFrom(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	d, err := repo.CreateDispute(callerCtx(), disputeRow("d-1", "o-1", "r-1", store.DisputeStatusOpen, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	d.Status = store.DisputeStatusRejected
	if _, err := repo.UpdateDispute(callerCtx(), d, store.DisputeStatusOpen, "admin-1"); err != nil {
		t.Fatal(err)
	}
	facts := disputeFactPayloads(t, pool)
	if len(facts) != 2 || facts[1].GetPreviousStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN ||
		facts[1].GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED || facts[1].GetVersion() != 2 {
		t.Fatalf("facts = %v", facts)
	}
}

// Scenario: Dispute escalation: A guarded update on a missing dispute is NotFound
func TestUpdateDisputeMissingIsNotFound(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	_, err := repo.UpdateDispute(callerCtx(), store.Dispute{ID: "no-such-id", Status: store.DisputeStatusInvestigating}, store.DisputeStatusInvestigating, "admin-1")
	if !errors.Is(err, store.ErrDisputeNotFound) || errors.Is(err, store.ErrDisputeNotInState) {
		t.Fatalf("err = %v, want ErrDisputeNotFound only", err)
	}
}
