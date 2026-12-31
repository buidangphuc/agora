package store_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/store"
)

func open(t *testing.T) (*store.Postgres, *pgxpool.Pool) {
	t.Helper()
	pool, err := postgres.Open(context.Background(), config.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 10})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return store.NewPostgres(pool), pool
}

func newParcel() parcel.Parcel {
	id := uuid.NewString()
	return parcel.Parcel{
		Code: "CC" + id[:10], Direction: parcel.ToBuyer, OrderID: "order-" + id, BuyerID: "buyer-" + id,
		SellerID: "seller-" + id, ShopID: "shop-" + id, FromProvince: 1, ToProvince: 1,
		AmountToCollect: 150000, GoodsValue: 150000, Currency: "VND",
	}
}

func create(t *testing.T, s *store.Postgres) parcel.Parcel {
	t.Helper()
	p := newParcel()
	made, err := s.Create(context.Background(), uuid.NewString(), p)
	if err != nil || !made {
		t.Fatalf("Create = %v, %v", made, err)
	}
	return p
}

func command(code string, to parcel.State, version int64) store.MoveCommand {
	return store.MoveCommand{Code: code, To: to, ExpectedVersion: version, Reason: parcel.NoAnswer, ActorID: "admin-1", RequestKey: uuid.NewString()}
}

func walk(t *testing.T, s *store.Postgres, code string, states ...parcel.State) parcel.Parcel {
	t.Helper()
	var got parcel.Parcel
	version := int64(1)
	for _, to := range states {
		var err error
		if got, err = s.Move(context.Background(), command(code, to, version)); err != nil {
			t.Fatalf("Move to %s: %v", to, err)
		}
		version = got.Version
	}
	return got
}

func count(t *testing.T, pool *pgxpool.Pool, from string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+from, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOneParcelPerOrder(t *testing.T) {
	s, pool := open(t)
	p := newParcel()
	for _, c := range []struct {
		event, code string
		made        bool
	}{{"e1", p.Code, true}, {"e1", p.Code, false}, {"e2", "CCother", false}} {
		q := p
		q.Code = c.code
		made, err := s.Create(context.Background(), c.event, q)
		if err != nil || made != c.made {
			t.Fatalf("Create(%s) = %v, %v", c.event, made, err)
		}
	}
	for _, table := range []string{"parcels", "parcel_events", "outbox_events"} {
		if n := count(t, pool, table); n != 1 {
			t.Errorf("%s holds %d rows, want 1", table, n)
		}
	}
	got, events, err := s.Get(context.Background(), p.Code)
	if err != nil || got.State != parcel.AwaitingPickup || got.Version != 1 || len(events) != 1 {
		t.Fatalf("Get = %+v, %v, %v", got, events, err)
	}
	other := newParcel()
	other.Code = p.Code
	if _, err := s.Create(context.Background(), "e3", other); !errors.Is(err, parcel.ErrCodeTaken) {
		t.Fatalf("a second order with the same code: %v", err)
	}
}

func TestTwoMovesAtOnceOneWins(t *testing.T) {
	s, pool := open(t)
	p := create(t, s)
	targets := []parcel.State{parcel.PickedUp, parcel.Cancelled}
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, to := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.Move(context.Background(), command(p.Code, to, 1))
		}()
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, parcel.ErrVersionChanged):
			t.Errorf("loser got %v", err)
		}
	}
	if won != 1 || count(t, pool, "parcel_events") != 2 || count(t, pool, "outbox_events") != 2 {
		t.Fatalf("won = %d, errs = %v", won, errs)
	}
}

func TestARepeatedRequestKeyChangesNothing(t *testing.T) {
	s, pool := open(t)
	p := create(t, s)
	cmd := command(p.Code, parcel.PickedUp, 1)
	cmd.Note = "left at the gate"
	for range 2 {
		got, err := s.Move(context.Background(), cmd)
		if err != nil || got.State != parcel.PickedUp || got.Version != 2 {
			t.Fatalf("Move = %+v, %v", got, err)
		}
	}
	other := cmd
	other.To = parcel.Cancelled
	if _, err := s.Move(context.Background(), other); !errors.Is(err, parcel.ErrMoveNotAllowed) {
		t.Fatalf("same key, another move: %v", err)
	}
	if n := count(t, pool, "outbox_events"); n != 2 {
		t.Fatalf("outbox rows = %d", n)
	}
}

func TestARefusedMoveWritesNothing(t *testing.T) {
	s, pool := open(t)
	p := create(t, s)
	for want, cmd := range map[error]store.MoveCommand{
		parcel.ErrNotFound:       command("CCmissing", parcel.PickedUp, 1),
		parcel.ErrVersionChanged: command(p.Code, parcel.PickedUp, 7),
		parcel.ErrMoveNotAllowed: command(p.Code, parcel.Delivered, 1),
		parcel.ErrReasonRequired: {Code: p.Code, To: parcel.Cancelled, ExpectedVersion: 1, RequestKey: "k"},
	} {
		if _, err := s.Move(context.Background(), cmd); !errors.Is(err, want) {
			t.Errorf("Move = %v, want %v", err, want)
		}
	}
	if count(t, pool, "parcel_events") != 1 || count(t, pool, "outbox_events") != 1 {
		t.Fatal("a refused move wrote a row")
	}
}

func TestCashIsWrittenAtDelivery(t *testing.T) {
	s, pool := open(t)
	cod := create(t, s)
	paid := newParcel()
	paid.AmountToCollect = 0
	if _, err := s.Create(context.Background(), "paid", paid); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{cod.Code, paid.Code} {
		got := walk(t, s, code, parcel.PickedUp, parcel.OutForDelivery, parcel.Delivered)
		if got.DeliveredAt == nil {
			t.Fatal("no delivered time")
		}
	}
	if count(t, pool, "cod_cash") != 1 || count(t, pool, "cod_cash WHERE parcel_code = $1 AND amount = 150000", cod.Code) != 1 {
		t.Fatal("cod_cash does not hold exactly the COD parcel")
	}
}

func TestListFiltersAndStats(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	moving, late, done := create(t, s), create(t, s), create(t, s)
	walk(t, s, moving.Code, parcel.PickedUp)
	walk(t, s, done.Code, parcel.PickedUp, parcel.OutForDelivery, parcel.Delivered)
	if _, err := pool.Exec(ctx, `UPDATE parcels SET promised_at = now() - interval '1 day', last_moved_at = now() - interval '5 days' WHERE code IN ($1, $2)`, late.Code, done.Code); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	stuckBefore := now.Add(-72 * time.Hour)
	list := func(f store.Filter) []string {
		f.Now, f.StuckBefore, f.Limit = now, stuckBefore, 10
		got, err := s.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, p := range got {
			codes = append(codes, p.Code)
		}
		slices.Sort(codes)
		return codes
	}
	sorted := func(codes ...string) []string { slices.Sort(codes); return codes }
	for name, c := range map[string]struct {
		filter store.Filter
		want   []string
	}{
		"all":      {store.Filter{}, sorted(moving.Code, late.Code, done.Code)},
		"state":    {store.Filter{States: []parcel.State{parcel.PickedUp}}, sorted(moving.Code)},
		"late":     {store.Filter{LateOnly: true}, sorted(late.Code)},
		"stuck":    {store.Filter{StuckOnly: true}, sorted(late.Code)},
		"code":     {store.Filter{Search: done.Code}, sorted(done.Code)},
		"order":    {store.Filter{Search: done.OrderID}, sorted(done.Code)},
		"partial":  {store.Filter{Search: done.OrderID[:8]}, nil},
		"shop":     {store.Filter{ShopID: moving.ShopID}, sorted(moving.Code)},
		"province": {store.Filter{ToProvince: 4}, nil},
		"future":   {store.Filter{CreatedFrom: ptr(now.Add(time.Hour))}, nil},
	} {
		if got := list(c.filter); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	stats, err := s.Stats(ctx, now, stuckBefore, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if stats.Late != 1 || stats.Stuck != 1 || stats.DeliveredToday != 1 || stats.ByState[parcel.PickedUp] != 1 || stats.ByState[parcel.AwaitingPickup] != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}

func ptr[T any](v T) *T { return &v }

func TestErasureHashesTheUserEverywhere(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	p := create(t, s)
	move := command(p.Code, parcel.PickedUp, 1)
	move.ActorID = "staff-to-erase"
	if _, err := s.Move(ctx, move); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{p.BuyerID, p.SellerID, p.BuyerID, move.ActorID} {
		if err := s.Erase(ctx, "erase-"+user, user); err != nil {
			t.Fatal(err)
		}
	}
	late := newParcel()
	late.BuyerID = p.BuyerID
	if _, err := s.Create(ctx, "late", late); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{p.Code, late.Code} {
		got, _, err := s.Get(ctx, code)
		if err != nil || got.BuyerID == p.BuyerID || len(got.BuyerID) != 64 {
			t.Fatalf("buyer of %s = %q, %v", code, got.BuyerID, err)
		}
	}
	if count(t, pool, "parcels WHERE buyer_id = $1 OR seller_id = $2", p.BuyerID, p.SellerID) != 0 {
		t.Fatal("an erased id is left")
	}
	if count(t, pool, "parcel_events WHERE actor_id = $1", move.ActorID) != 0 {
		t.Fatal("the id of an erased actor is left")
	}
	_, history, err := s.Get(ctx, p.Code)
	if err != nil || len(history) != 2 || len(history[1].ActorID) != 64 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	if err := s.Purge(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if count(t, pool, "erased_users") != 0 || count(t, pool, "processed_events") != 0 {
		t.Fatal("purge left rows")
	}
}

func TestAMoveWaitsForTheErasureOfItsActor(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	p := create(t, s)
	move := command(p.Code, parcel.PickedUp, 1)
	move.ActorID = "staff-erased-during-the-move"
	erasure, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = erasure.Rollback(ctx) }()
	sum := sha256.Sum256([]byte(move.ActorID))
	if _, err := erasure.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "logistics-user:"+move.ActorID); err != nil {
		t.Fatal(err)
	}
	if _, err := erasure.Exec(ctx, `INSERT INTO erased_users (user_hash, erased_at) VALUES ($1, now())`, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	moved := make(chan error, 1)
	go func() {
		_, err := s.Move(ctx, move)
		moved <- err
	}()
	select {
	case err := <-moved:
		t.Fatalf("Move did not wait for the erasure: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := erasure.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-moved; err != nil {
		t.Fatal(err)
	}
	if count(t, pool, "parcel_events WHERE actor_id = $1", move.ActorID) != 0 {
		t.Fatal("the id of an erased actor is stored")
	}
}

func TestChecksHoldTheContractValues(t *testing.T) {
	_, pool := open(t)
	quoted := func(values []string) []string {
		var out []string
		for _, v := range values {
			out = append(out, fmt.Sprintf("'%s'::text", v))
		}
		return out
	}
	states, directions, reasons := []string{}, []string{}, []string{""}
	for _, v := range parcel.States {
		states = append(states, string(v))
	}
	for _, v := range parcel.Directions {
		directions = append(directions, string(v))
	}
	for _, v := range parcel.Reasons {
		reasons = append(reasons, string(v))
	}
	for name, want := range map[string][]string{
		"parcels_state_check": states, "parcel_events_state_check": states,
		"parcels_direction_check": directions, "parcel_events_reason_check": reasons,
	} {
		var def string
		if err := pool.QueryRow(context.Background(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, name).Scan(&def); err != nil {
			t.Fatal(name, err)
		}
		if list := "ARRAY[" + strings.Join(quoted(want), ", ") + "]"; !strings.Contains(def, list) {
			t.Errorf("%s = %s, want %s", name, def, list)
		}
	}
}

func TestNoCodeValueIsTypedIntoSQL(t *testing.T) {
	sqlguard.Check(t, ".")
}
