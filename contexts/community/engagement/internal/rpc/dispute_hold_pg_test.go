package rpc_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type takeoverOrder struct {
	mu         sync.Mutex
	asked      []string
	confirmed  bool
	loseAnswer bool
	fixed      bool
	working    func(ctx context.Context)
}

func (o *takeoverOrder) OpenDisputeHold(ctx context.Context, _, _, disputeID, _ string) (string, int64, bool, error) {
	o.mu.Lock()
	o.asked = append(o.asked, disputeID)
	lose, confirmed, working := o.loseAnswer, o.confirmed, o.working
	o.loseAnswer = false
	o.mu.Unlock()
	if confirmed {
		return "", 0, false, upstream.ErrDisputeOpen
	}
	if working != nil {
		working(ctx)
	}
	if lose {
		return "", 0, false, upstream.ErrHoldUnavailable
	}
	if ctx.Err() != nil {
		return "", 0, false, upstream.ErrHoldUnavailable
	}
	return "seller-1", heldLimit, o.fixed, nil
}

func (o *takeoverOrder) calls() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.asked...)
}

type stoppingRepo struct {
	store.DisputeRepository
	stop   bool
	before func()
}

func (r *stoppingRepo) CreateDispute(ctx context.Context, d store.Dispute) (store.Dispute, error) {
	if r.stop {
		r.stop = false
		return store.Dispute{}, errors.New("the process stopped")
	}
	if r.before != nil {
		r.before()
	}
	return r.DisputeRepository.CreateDispute(ctx, d)
}

type holdFixture struct {
	h          *rpc.Handler
	app, owner *pgxpool.Pool
	order      *takeoverOrder
	repo       *stoppingRepo
}

func newHoldFixture(t *testing.T) *holdFixture {
	t.Helper()
	db := testkit.MigratedDB(t)
	open := func(url string) *pgxpool.Pool {
		pool, err := pgxpool.New(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	f := &holdFixture{app: open(db.App), owner: open(db.Owner), order: &takeoverOrder{}}
	facts, err := outbox.NewStore(f.app, "engagement_outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	f.repo = &stoppingRepo{DisputeRepository: store.NewPostgresDisputeRepository(f.app, facts)}
	f.h = newHandler(t, deps{disputes: engagement.NewDisputeService(f.repo, f.order, permissiveGate(), nil)})
	return f
}

func (f *holdFixture) create(ctx context.Context) (*engagementv1.CreateDisputeResponse, error) {
	return f.h.CreateDispute(ctx, &engagementv1.CreateDisputeRequest{ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER, OrderId: "o-1", ReturnId: "r-1", Reason: "broken"})
}

func (f *holdFixture) stored(t *testing.T) (disputes, events []string) {
	t.Helper()
	read := func(query string) []string {
		rows, err := f.owner.Query(context.Background(), query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	return read(`SELECT id FROM disputes`), read(`SELECT aggregate_id FROM engagement_outbox_events`)
}

func (f *holdFixture) assertStored(t *testing.T, id string) {
	t.Helper()
	disputes, events := f.stored(t)
	if len(disputes) != 1 || disputes[0] != id || len(events) != 1 || events[0] != "o-1" {
		t.Fatalf("disputes = %v, events = %v, want %s and one event", disputes, events, id)
	}
}

func (f *holdFixture) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := f.owner.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

// Scenario: Dispute hold: A hold without a dispute is taken over
func TestAHoldWithoutADisputeIsTakenOver(t *testing.T) {
	refuse := func(table string) string {
		return `CREATE FUNCTION refuse_row() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$ LANGUAGE plpgsql;
			CREATE TRIGGER refuse_row BEFORE INSERT ON ` + table + ` FOR EACH ROW EXECUTE FUNCTION refuse_row();`
	}
	mend := func(table string) string {
		return `DROP TRIGGER refuse_row ON ` + table + `; DROP FUNCTION refuse_row();`
	}
	for name, c := range map[string]struct {
		stop, mend func(t *testing.T, f *holdFixture)
		want       codes.Code
	}{
		"answer lost": {stop: func(_ *testing.T, f *holdFixture) { f.order.loseAnswer = true }, want: codes.Unavailable},
		"stopped":     {stop: func(_ *testing.T, f *holdFixture) { f.repo.stop = true }, want: codes.Internal},
		"row refused": {
			stop: func(t *testing.T, f *holdFixture) { f.exec(t, refuse("disputes")) },
			mend: func(t *testing.T, f *holdFixture) { f.exec(t, mend("disputes")) },
			want: codes.Internal,
		},
		"event refused": {
			stop: func(t *testing.T, f *holdFixture) { f.exec(t, refuse("engagement_outbox_events")) },
			mend: func(t *testing.T, f *holdFixture) { f.exec(t, mend("engagement_outbox_events")) },
			want: codes.Internal,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			c.stop(t, f)
			if _, err := f.create(userCtx("buyer-1")); status.Code(err) != c.want {
				t.Fatalf("first try = %v, want %v", err, c.want)
			}
			if disputes, events := f.stored(t); len(disputes) != 0 || len(events) != 0 {
				t.Fatalf("after the stop: disputes = %v, events = %v", disputes, events)
			}
			if c.mend != nil {
				c.mend(t, f)
			}
			res, err := f.create(userCtx("buyer-1"))
			if err != nil {
				t.Fatalf("second try: %v", err)
			}
			asked := f.order.calls()
			if len(asked) != 2 || asked[0] == asked[1] || res.GetDispute().GetId() != asked[1] {
				t.Fatalf("order heard %v, dispute = %s", asked, res.GetDispute().GetId())
			}
			f.assertStored(t, asked[1])
		})
	}
}

// Scenario: Dispute hold: A lost answer does not store a second dispute
func TestALostAnswerStoresNoSecondDispute(t *testing.T) {
	f := newHoldFixture(t)
	first, err := f.create(userCtx("buyer-1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.create(userCtx("buyer-1"))
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("second try = %v, want AlreadyExists", err)
	}
	assertReason(t, err, "DISPUTE_OPEN")
	if asked := f.order.calls(); len(asked) != 1 {
		t.Fatalf("order heard %v, want one call", asked)
	}
	f.assertStored(t, first.GetDispute().GetId())
}

// Scenario: Dispute hold: Two tries at once store one dispute
func TestTwoTriesAtOnceStoreOneDispute(t *testing.T) {
	f := newHoldFixture(t)
	var both sync.WaitGroup
	both.Add(2)
	f.order.working = func(context.Context) { both.Done(); both.Wait() }

	var wg sync.WaitGroup
	ids := make([]string, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() {
			res, err := f.create(userCtx("buyer-1"))
			ids[i], errs[i] = res.GetDispute().GetId(), err
		})
	}
	wg.Wait()

	won, lost := 0, 1
	if errs[0] != nil {
		won, lost = 1, 0
	}
	if errs[won] != nil || status.Code(errs[lost]) != codes.AlreadyExists {
		t.Fatalf("errors = %v, want one OK and one AlreadyExists", errs)
	}
	f.assertStored(t, ids[won])
}

// Scenario: Dispute hold: A caller who leaves does not leave a hold behind
func TestACallerWhoLeavesStillGetsHisDispute(t *testing.T) {
	leaving := func() (context.Context, context.CancelFunc) {
		parent, cancel := context.WithCancel(context.Background())
		return principalCtxFrom(parent, "buyer-1", auth.TypeUser, userScopes...), cancel
	}
	t.Run("before_the_hold", func(t *testing.T) {
		f := newHoldFixture(t)
		ctx, cancel := leaving()
		cancel()
		if _, err := f.create(ctx); status.Code(err) != codes.Canceled {
			t.Fatalf("err = %v, want Canceled", err)
		}
		if disputes, events := f.stored(t); len(f.order.calls()) != 0 || len(disputes) != 0 || len(events) != 0 {
			t.Fatalf("calls = %v, disputes = %v, events = %v", f.order.calls(), disputes, events)
		}
		if _, err := f.create(userCtx("buyer-1")); err != nil {
			t.Fatalf("the next try: %v", err)
		}
	})
	for name, seenByOrder := range map[string]bool{"during_the_hold": true, "after_the_hold": false} {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			ctx, cancel := leaving()
			defer cancel()
			var duringErr error
			if seenByOrder {
				f.order.working = func(own context.Context) {
					cancel()
					duringErr = own.Err()
				}
			} else {
				f.repo.before = cancel
			}
			if _, err := f.create(ctx); err != nil {
				t.Fatalf("CreateDispute: %v", err)
			}
			if duringErr != nil {
				t.Fatalf("order saw the cancel: %v", duringErr)
			}
			f.assertStored(t, f.order.calls()[0])
			if _, err := f.create(userCtx("buyer-1")); status.Code(err) != codes.AlreadyExists {
				t.Fatalf("the next try = %v, want AlreadyExists", err)
			}
		})
	}
}

// Scenario: Dispute escalation: Buyer escalates a rejected return
func TestTheFixedAwardOfOrderIsStored(t *testing.T) {
	f := newHoldFixture(t)
	f.order.fixed = true
	res, err := f.create(userCtx("buyer-1"))
	if err != nil {
		t.Fatalf("CreateDispute: %v", err)
	}
	var stored bool
	if err := f.owner.QueryRow(context.Background(), `SELECT award_fixed FROM disputes WHERE id = $1`, res.GetDispute().GetId()).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !res.GetDispute().GetAwardFixed() || !stored {
		t.Fatalf("award_fixed: answer = %v, stored = %v, want true", res.GetDispute().GetAwardFixed(), stored)
	}
}
