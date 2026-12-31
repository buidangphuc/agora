package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

type ruleRig struct {
	repo   *store.PostgresListingRepository
	pool   *pgxpool.Pool
	writer *store.PgTxWriter
	copies *store.ShopCopies
}

func newRuleRig(t *testing.T) ruleRig {
	t.Helper()
	repo, pool := newPGRepo(t.Context(), t)
	w := modWriter(t, pool)
	return ruleRig{repo: repo, pool: pool, writer: w, copies: store.NewShopCopies(repo, w, anyRow)}
}

func anyRow(l store.Listing) (store.OutboxRow, error) {
	return store.OutboxRow{
		EventID: newID(), AggregateType: "Listing", AggregateID: l.ID,
		EventType: "platform.listing.v1.ListingChanged", Payload: []byte{1},
	}, nil
}

func (r ruleRig) shop(t *testing.T, owner, status string, version int64) {
	t.Helper()
	s := shopOf("shop-"+owner, owner, version)
	s.Status = status
	if err := r.copies.ApplyShop(t.Context(), s); err != nil {
		t.Errorf("apply shop %s v%d: %v", status, version, err)
	}
}

func (r ruleRig) account(t *testing.T, owner string, held bool, at int) {
	t.Helper()
	apply := r.writer.RestoreSellerListings
	if held {
		apply = r.writer.HoldSellerListings
	}
	if _, err := apply(t.Context(), owner, newID(), holdT0.Add(time.Duration(at)*time.Minute), anyRow); err != nil {
		t.Fatal(err)
	}
}

func (r ruleRig) expect(t *testing.T, id, status, reason string) {
	t.Helper()
	got := holdState(t, r.pool, id)
	if got.status != status || got.reason != reason {
		t.Errorf("%s = %s %q, want %s %q", id, got.status, got.reason, status, reason)
	}
}

func (r ruleRig) events(t *testing.T) int {
	t.Helper()
	return countRows(t, r.pool, `SELECT count(*) FROM outbox_events`)
}

func (r ruleRig) decide(ctx context.Context, id, to string) (store.Listing, error) {
	l, err := r.repo.Get(ctx, id)
	if err != nil {
		return store.Listing{}, err
	}
	return r.writer.ModerateTx(ctx, id, l.Status, l.UpdatedAt, store.ModerationUpdate{ToStatus: store.ListingStatus(to), DecidedAt: time.Now().UTC()}, anyRow)
}

func TestPublishAndCloseLeaveNothingOnSale(t *testing.T) {
	r := newRuleRig(t)
	for round := range 10 {
		owner := fmt.Sprintf("owner-%d", round)
		r.shop(t, owner, "active", 1)
		drafts := make([]store.Listing, 20)
		for i := range drafts {
			id := fmt.Sprintf("%s-%d", owner, i)
			seedOwned(t, r.repo, r.pool, id, owner, "draft")
			l, err := r.repo.Get(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			l.Status, l.LoadedStatus, l.LoadedUpdatedAt, l.RequireSelling = "published", "draft", l.UpdatedAt, true
			drafts[i] = l
		}
		var wg sync.WaitGroup
		for i, l := range drafts {
			if i == len(drafts)/2 {
				wg.Go(func() { r.shop(t, owner, "closed", 2) })
			}
			wg.Go(func() {
				if _, err := r.writer.UpdateTx(t.Context(), l, anyRow); err != nil && !errors.Is(err, store.ErrShopNotSelling) {
					t.Errorf("publish %s: %v", l.ID, err)
				}
			})
		}
		wg.Wait()
		if n := countRows(t, r.pool, `SELECT count(*) FROM listings WHERE seller_id = $1 AND status = 'published'`, owner); n != 0 {
			t.Fatalf("round %d: %d listings on sale in a closed shop", round, n)
		}
	}
}

func TestApproveAndCloseLeaveNothingOnSale(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = fmt.Sprintf("w-%d", i)
		seedOwned(t, r.repo, r.pool, ids[i], "owner-1", "pending_review")
	}
	var wg sync.WaitGroup
	for i, id := range ids {
		if i == len(ids)/2 {
			wg.Go(func() { r.shop(t, "owner-1", "closed", 2) })
		}
		wg.Go(func() {
			if _, err := r.decide(t.Context(), id, "published"); err != nil {
				t.Errorf("approve %s: %v", id, err)
			}
		})
	}
	wg.Wait()
	for _, id := range ids {
		if got := holdState(t, r.pool, id); got.status != "held" || got.prior != "published" {
			t.Errorf("%s = %+v, want held with prior published", id, got)
		}
	}
}

func TestClosingHoldsOnlyWhatIsOnSale(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	for _, st := range []string{"published", "pending_review", "draft", "banned"} {
		seedOwned(t, r.repo, r.pool, st, "owner-1", st)
	}
	r.shop(t, "owner-1", "closed", 2)
	r.expect(t, "published", "held", "shop_not_active")
	for _, st := range []string{"pending_review", "draft", "banned"} {
		r.expect(t, st, st, "")
	}
	r.shop(t, "owner-1", "active", 3)
	r.expect(t, "published", "published", "")
	if n := r.events(t); n != 2 {
		t.Errorf("events = %d, want 2", n)
	}
}

func TestAnOldShopEventReleasesNothing(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	seedOwned(t, r.repo, r.pool, "l-1", "owner-1", "published")
	r.shop(t, "owner-1", "closed", 3)
	before := r.events(t)
	r.shop(t, "owner-1", "closed", 3)
	r.shop(t, "owner-1", "active", 2)
	r.expect(t, "l-1", "held", "shop_not_active")
	if n := r.events(t); n != before {
		t.Errorf("events = %d, want %d", n, before)
	}
}

func TestAShopLargerThanABatchIsHeld(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	if _, err := r.pool.Exec(t.Context(), `INSERT INTO listings (id, title, description, price, currency, status, seller_id, image_keys, category_id, stock, shop_id)
		SELECT 'big-' || n, 't', '', 1, 'VND', 'published', 'owner-1', '{}', '', 1, 'shop-1' FROM generate_series(1, 1200) n`); err != nil {
		t.Fatal(err)
	}
	r.shop(t, "owner-1", "closed", 2)
	if n := countRows(t, r.pool, `SELECT count(*) FROM listings WHERE status = 'held' AND moderation_reason_code = 'shop_not_active'`); n != 1200 {
		t.Errorf("held = %d, want 1200", n)
	}
	if n := r.events(t); n != 1200 {
		t.Errorf("events = %d, want 1200", n)
	}
}

func TestTwoReasonsEndOneAtATime(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	seedOwned(t, r.repo, r.pool, "sold", "owner-1", "published")
	seedOwned(t, r.repo, r.pool, "waiting", "owner-1", "pending_review")
	r.account(t, "owner-1", true, 1)
	r.shop(t, "owner-1", "closed", 2)
	r.expect(t, "sold", "held", "seller_enforcement")
	r.account(t, "owner-1", false, 2)
	r.expect(t, "sold", "held", "shop_not_active")
	r.expect(t, "waiting", "pending_review", "")
	r.shop(t, "owner-1", "active", 3)
	r.expect(t, "sold", "published", "")
}

func TestReopeningDoesNotLiftABan(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	seedOwned(t, r.repo, r.pool, "sold", "owner-1", "published")
	r.shop(t, "owner-1", "closed", 2)
	r.account(t, "owner-1", true, 1)
	r.expect(t, "sold", "held", "seller_enforcement")
	r.shop(t, "owner-1", "active", 3)
	r.expect(t, "sold", "held", "seller_enforcement")
	r.account(t, "owner-1", false, 2)
	r.expect(t, "sold", "published", "")
}

func TestAnApprovalInAClosedShopWaits(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	seedOwned(t, r.repo, r.pool, "waiting", "owner-1", "pending_review")
	r.shop(t, "owner-1", "closed", 2)
	got, err := r.decide(t.Context(), "waiting", "published")
	if err != nil || got.Status != "held" {
		t.Fatalf("approval = %q, %v, want held", got.Status, err)
	}
	r.expect(t, "waiting", "held", "shop_not_active")
	r.shop(t, "owner-1", "active", 3)
	r.expect(t, "waiting", "published", "")
}

func TestABannedListingStaysBannedAfterReopening(t *testing.T) {
	r := newRuleRig(t)
	r.shop(t, "owner-1", "active", 1)
	seedOwned(t, r.repo, r.pool, "bad", "owner-1", "published")
	seedOwned(t, r.repo, r.pool, "poor", "owner-1", "published")
	r.shop(t, "owner-1", "closed", 2)

	audited := 0
	svc := listing.NewListingServiceWithOutbox(r.repo, r.writer).WithAudit(auditx.NewGate(auditDuring(func(context.Context) error {
		audited++
		return nil
	}), nil))
	if _, err := svc.ModerateListing(t.Context(), listing.ModerateInput{ListingID: "bad", Decision: listing.DecisionApprove}, "admin-1", anyRow); !errors.Is(err, listing.ErrTransitionNotAllowed) {
		t.Errorf("approve a held listing = %v, want ErrTransitionNotAllowed", err)
	}
	for id, d := range map[string]listing.ModerationDecision{"bad": listing.DecisionBan, "poor": listing.DecisionReject} {
		if _, err := svc.ModerateListing(t.Context(), listing.ModerateInput{ListingID: id, Decision: d, ReasonCode: "scam"}, "admin-1", anyRow); err != nil {
			t.Fatalf("%s %s: %v", d, id, err)
		}
	}
	r.expect(t, "bad", "banned", "scam")
	r.expect(t, "poor", "rejected", "scam")
	r.shop(t, "owner-1", "active", 3)
	r.expect(t, "bad", "banned", "scam")
	r.expect(t, "poor", "rejected", "scam")
	if holdState(t, r.pool, "bad").prior != "" || audited != 2 {
		t.Errorf("prior = %q, audit entries = %d, want none and 2", holdState(t, r.pool, "bad").prior, audited)
	}
}
