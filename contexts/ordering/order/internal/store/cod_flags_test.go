package store_test

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type flagRig struct {
	*endingRig
	flags *store.PostgresCodFlagRepository
	next  int
}

func newFlagRig(t *testing.T) *flagRig {
	t.Helper()
	r := newEndingRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
		store.WithCodFlagRule(store.CodFlagRule{Window: 720 * time.Hour, MinOrders: 5, Percent: 20}))
	return &flagRig{endingRig: r, flags: store.NewPostgresCodFlagRepository(r.pool)}
}

func (r *flagRig) cashOrder(seller string, status store.OrderStatus) string {
	r.t.Helper()
	r.next++
	id := fmt.Sprintf("o-%d", r.next)
	var completed *time.Time
	if status == store.OrderStatusCompleted {
		at := time.Now().Add(-time.Hour)
		completed = &at
	}
	mustExec(r.t, r.pool, `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, payment_method, completed_at, delivered_at)
		VALUES ($1, 'b', $2, $3, 100000, $4, $5, $5)`, id, seller, int32(status), r.next%2, completed)
	mustExec(r.t, r.pool, `INSERT INTO order_items (id, order_id, listing_id, title, quantity, unit_price, position, goods_value) VALUES ($1, $2, 'l', 't', 1, 100000, 1, 100000)`, "it-"+id, id)
	return id
}

func (r *flagRig) approvedReturn(orderID, seller string) string {
	r.t.Helper()
	r.next++
	id := fmt.Sprintf("r-%d", r.next)
	mustExec(r.t, r.pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status, kind)
		VALUES ($1, $2, 'b', $3, 'hỏng', 1000, 1000, 2, 'refund_only')`, id, orderID, seller)
	return id
}

func (r *flagRig) settle(returnID string) {
	r.t.Helper()
	if _, err := settleCash(r.t.Context(), r.returns, returnID); err != nil {
		r.t.Fatal(err)
	}
}

func (r *flagRig) settleOrders(seller string, n int, status store.OrderStatus) {
	r.t.Helper()
	for range n {
		r.settle(r.approvedReturn(r.cashOrder(seller, status), seller))
	}
}

func (r *flagRig) deliver(seller string, n int) {
	r.t.Helper()
	for range n {
		r.cashOrder(seller, store.OrderStatusCompleted)
	}
}

func (r *flagRig) open(seller string) []store.SellerCodFlag {
	r.t.Helper()
	all, _, err := r.flags.ListCodFlags(r.t.Context(), store.CodFlagOpen, store.CodFlagCursor{}, 100)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []store.SellerCodFlag
	for _, f := range all {
		if f.SellerID == seller {
			out = append(out, f)
		}
	}
	return out
}

func (r *flagRig) wantFlag(seller string, settled, delivered int32) store.SellerCodFlag {
	r.t.Helper()
	got := r.open(seller)
	if len(got) != 1 || got[0].SettledCount != settled || got[0].DeliveredCount != delivered {
		r.t.Fatalf("flags of %s = %+v, want one with %d of %d", seller, got, settled, delivered)
	}
	return got[0]
}

func (r *flagRig) wantNoFlag(seller string) {
	r.t.Helper()
	if got := r.open(seller); len(got) != 0 {
		r.t.Fatalf("flags of %s = %+v, want none", seller, got)
	}
}

func TestTheFlagNeedsEnoughOrdersAndAHighShare(t *testing.T) {
	r := newFlagRig(t)
	done := store.OrderStatusCompleted

	r.settleOrders("few", 4, done)
	r.wantNoFlag("few")

	r.deliver("low", 20)
	r.settleOrders("low", 5, done)
	r.wantNoFlag("low")

	r.deliver("high", 19)
	r.settleOrders("high", 5, done)
	r.wantFlag("high", 5, 24)
	r.settleOrders("high", 1, done)
	r.wantFlag("high", 6, 25)
}

func TestOnlyRecentCashOrdersCount(t *testing.T) {
	r := newFlagRig(t)
	r.settleOrders("old", 4, store.OrderStatusCompleted)
	mustExec(t, r.pool, `UPDATE order_undos SET cash_reported_at = now() - interval '31 days'`)
	r.settleOrders("old", 1, store.OrderStatusCompleted)
	r.wantNoFlag("old")

	r.deliver("mixed", 30)
	mustExec(t, r.pool, `UPDATE orders SET payment_method = 2, paid_at = now() WHERE seller_id = 'mixed'`)
	r.settleOrders("mixed", 5, store.OrderStatusCompleted)
	r.wantFlag("mixed", 5, 5)
}

func TestPartialReturnsOfOneOrderCountOnce(t *testing.T) {
	r := newFlagRig(t)
	order := r.cashOrder("s", store.OrderStatusCompleted)
	for range 5 {
		r.settle(r.approvedReturn(order, "s"))
	}
	r.wantNoFlag("s")
}

func TestSettledOrdersStillShippedCountAsDelivered(t *testing.T) {
	r := newFlagRig(t)
	r.settleOrders("s", 5, store.OrderStatusShipped)
	r.wantFlag("s", 5, 5)
}

func TestTwoSettlementsAtOnceLeaveOneFlag(t *testing.T) {
	r := newFlagRig(t)
	r.settleOrders("s", 3, store.OrderStatusCompleted)
	ids := []string{
		r.approvedReturn(r.cashOrder("s", store.OrderStatusCompleted), "s"),
		r.approvedReturn(r.cashOrder("s", store.OrderStatusCompleted), "s"),
	}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if _, err := settleCash(t.Context(), r.returns, id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	r.wantFlag("s", 5, 5)
}

func TestAResolvedFlagRestartsTheCount(t *testing.T) {
	r := newFlagRig(t)
	r.settleOrders("s", 5, store.OrderStatusCompleted)
	f := r.wantFlag("s", 5, 5)
	got, err := r.flags.ResolveCodFlag(t.Context(), f.ID, store.CodFlagDismissed, "hàng tươi sống", "ops")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.CodFlagResolved || got.Outcome != store.CodFlagDismissed || got.Note != "hàng tươi sống" || got.ResolvedAt == nil {
		t.Fatalf("resolved flag = %+v", got)
	}
	r.settleOrders("s", 1, store.OrderStatusCompleted)
	r.wantNoFlag("s")
	r.settleOrders("s", 4, store.OrderStatusCompleted)
	r.wantFlag("s", 5, 5)
}

func TestOnlyOneResolveWins(t *testing.T) {
	r := newFlagRig(t)
	r.settleOrders("s", 5, store.OrderStatusCompleted)
	id := r.wantFlag("s", 5, 5).ID
	errs := make(chan error, 4)
	for range cap(errs) {
		go func() {
			_, err := r.flags.ResolveCodFlag(t.Context(), id, store.CodFlagActioned, "khóa shop", "ops")
			errs <- err
		}()
	}
	wins := 0
	for range cap(errs) {
		if err := <-errs; err == nil {
			wins++
		} else if !errors.Is(err, store.ErrCodFlagNotOpen) {
			t.Errorf("loser = %v, want ErrCodFlagNotOpen", err)
		}
	}
	if wins != 1 {
		t.Fatalf("wins = %d, want 1", wins)
	}
	if _, err := r.flags.ResolveCodFlag(t.Context(), "none", store.CodFlagActioned, "x", "ops"); !errors.Is(err, store.ErrCodFlagNotFound) {
		t.Fatalf("resolve of an unknown flag = %v, want ErrCodFlagNotFound", err)
	}
}

func TestFlagsArePagedOldestFirst(t *testing.T) {
	r := newFlagRig(t)
	for i, seller := range []string{"s-c", "s-a", "s-b"} {
		r.settleOrders(seller, 5, store.OrderStatusCompleted)
		mustExec(t, r.pool, `UPDATE seller_cod_flags SET created_at = now() - make_interval(hours => $1) WHERE seller_id = $2`, 10-i, seller)
	}
	r.settleOrders("s-c", 17, store.OrderStatusCompleted)

	var sellers []string
	var after store.CodFlagCursor
	for {
		page, total, err := r.flags.ListCodFlags(t.Context(), store.CodFlagOpen, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if total != 3 {
			t.Fatalf("total = %d, want 3", total)
		}
		for _, f := range page {
			sellers = append(sellers, f.SellerID)
			want := min(int(f.SettledCount), 20)
			if len(f.SettledReturns) != want {
				t.Errorf("%s lists %d returns, want %d", f.SellerID, len(f.SettledReturns), want)
			}
			for i := 1; i < len(f.SettledReturns); i++ {
				if f.SettledReturns[i].SettledAt.After(f.SettledReturns[i-1].SettledAt) {
					t.Errorf("%s: the returns are not newest first", f.SellerID)
				}
			}
			after = store.CodFlagCursor{CreatedAt: f.CreatedAt, ID: f.ID}
		}
		if len(page) < 2 {
			break
		}
	}
	if got := fmt.Sprint(sellers); got != "[s-c s-a s-b]" {
		t.Fatalf("sellers = %s, want the oldest flag first", got)
	}
}

func TestErasingASellerRemovesTheFlags(t *testing.T) {
	r := newFlagRig(t)
	for _, seller := range []string{"gone", "stays"} {
		r.settleOrders(seller, 5, store.OrderStatusCompleted)
	}
	if _, err := r.flags.ResolveCodFlag(t.Context(), r.wantFlag("gone", 5, 5).ID, store.CodFlagDismissed, "x", "ops"); err != nil {
		t.Fatal(err)
	}
	r.settleOrders("gone", 5, store.OrderStatusCompleted)
	if n := countRows(t, r.pool, `SELECT count(*) FROM seller_cod_flags WHERE seller_id = 'gone'`); n != 2 {
		t.Fatalf("flags before the erasure = %d, want 2", n)
	}
	if err := r.orders.EraseUser(t.Context(), "gone"); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM seller_cod_flags WHERE seller_id = 'gone'`); n != 0 {
		t.Fatalf("flags after the erasure = %d, want 0", n)
	}
	r.wantFlag("stays", 5, 5)
}

func (r *flagRig) settleGoodwill(seller string, n int, actor store.By) []string {
	r.t.Helper()
	var ids []string
	for range n {
		u, err := r.returns.RefundGoodwill(r.t.Context(), r.cashOrder(seller, store.OrderStatusCompleted), actor,
			store.Goodwill{RefundID: uid("g"), Goods: 100000, Note: "n"}, time.Now())
		if err != nil {
			r.t.Fatal(err)
		}
		if _, err := r.returns.ReportCashPaid(r.t.Context(), u.ReturnID, store.By{}); err != nil {
			r.t.Fatal(err)
		}
		ids = append(ids, u.ReturnID)
	}
	return ids
}

func TestAGoodwillRefundByStaffDoesNotRaiseTheFlag(t *testing.T) {
	r := newFlagRig(t)
	byStaffIDs := r.settleGoodwill("s-staff", 5, byStaff)
	r.wantNoFlag("s-staff")
	r.settleOrders("s-staff", 5, store.OrderStatusCompleted)
	flag := r.wantFlag("s-staff", 5, 10)
	listed, _, err := r.flags.ListCodFlags(t.Context(), store.CodFlagOpen, store.CodFlagCursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range listed {
		if f.ID != flag.ID {
			continue
		}
		if len(f.SettledReturns) != 5 {
			t.Fatalf("%d settled returns are listed", len(f.SettledReturns))
		}
		for _, ret := range f.SettledReturns {
			if slices.Contains(byStaffIDs, ret.ReturnID) {
				t.Fatalf("a refund of staff is listed: %+v", ret)
			}
		}
		return
	}
	t.Fatal("the flag is not listed")
}

func TestGoodwillRefundsOfTheSellerRaiseTheFlag(t *testing.T) {
	r := newFlagRig(t)
	ids := r.settleGoodwill("s-own", 5, bySeller)
	flag := r.wantFlag("s-own", 5, 5)
	listed, _, err := r.flags.ListCodFlags(t.Context(), store.CodFlagOpen, store.CodFlagCursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range listed {
		if f.ID != flag.ID {
			continue
		}
		for _, ret := range f.SettledReturns {
			if !slices.Contains(ids, ret.ReturnID) {
				t.Fatalf("listed %+v", ret)
			}
		}
		if len(f.SettledReturns) != 5 {
			t.Fatalf("%d settled returns are listed", len(f.SettledReturns))
		}
	}
}

func (r *flagRig) loses(returnID string) {
	r.t.Helper()
	if _, _, err := r.returns.RuleReturn(r.t.Context(), buyerWins(r.returns, returnID), time.Now()); err != nil {
		r.t.Fatal(err)
	}
}

func TestLostRulingsRaiseTheFlag(t *testing.T) {
	r := newFlagRig(t)
	var ids []string
	for range 3 {
		id := r.approvedReturn(r.cashOrder("s-lost", store.OrderStatusCompleted), "s-lost")
		if _, err := refundReturn(t.Context(), r.returns, id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for range 2 {
		u, err := r.returns.RefundGoodwill(t.Context(), r.cashOrder("s-lost", store.OrderStatusCompleted), byStaff,
			store.Goodwill{RefundID: uid("g"), Goods: 100000, Note: "n"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ReturnID)
	}
	for _, id := range ids {
		r.loses(id)
	}
	flag := r.wantFlag("s-lost", 5, 5)
	listed, _, err := r.flags.ListCodFlags(t.Context(), store.CodFlagOpen, store.CodFlagCursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range listed {
		if f.ID != flag.ID {
			continue
		}
		for _, ret := range f.SettledReturns {
			if !slices.Contains(ids, ret.ReturnID) || ret.SettledAt.IsZero() {
				t.Errorf("listed %+v", ret)
			}
		}
		if len(f.SettledReturns) != 5 {
			t.Errorf("listed %d returns", len(f.SettledReturns))
		}
	}
}

func TestAReportAndItsRulingCountOnce(t *testing.T) {
	r := newFlagRig(t)
	r.deliver("s-once", 14)
	for range 4 {
		id := r.approvedReturn(r.cashOrder("s-once", store.OrderStatusCompleted), "s-once")
		r.settle(id)
		r.loses(id)
	}
	r.wantNoFlag("s-once")
	fifth := r.approvedReturn(r.cashOrder("s-once", store.OrderStatusCompleted), "s-once")
	sixth := r.approvedReturn(r.cashOrder("s-once", store.OrderStatusCompleted), "s-once")
	for _, id := range []string{fifth, sixth} {
		if _, err := refundReturn(t.Context(), r.returns, id); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { r.loses(fifth) })
	wg.Go(func() {
		if _, err := r.returns.ReportCashPaid(t.Context(), sixth, bySeller); err != nil {
			t.Error(err)
		}
	})
	wg.Wait()
	r.wantFlag("s-once", 6, 20)
}

func TestAReportAfterAResolvedRulingRaisesNoNewFlag(t *testing.T) {
	r := newFlagRig(t)
	var ids []string
	for range 5 {
		id := r.approvedReturn(r.cashOrder("s-paid", store.OrderStatusCompleted), "s-paid")
		if _, err := refundReturn(t.Context(), r.returns, id); err != nil {
			t.Fatal(err)
		}
		r.loses(id)
		ids = append(ids, id)
	}
	f := r.wantFlag("s-paid", 5, 5)
	if _, err := r.flags.ResolveCodFlag(t.Context(), f.ID, store.CodFlagActioned, "nhắc", "ops"); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if _, err := r.returns.ReportCashPaid(t.Context(), id, bySeller); err != nil {
			t.Fatal(err)
		}
	}
	r.wantNoFlag("s-paid")
}

func TestAReportAfterARulingKeepsTheTimeOfTheRuling(t *testing.T) {
	r := newFlagRig(t)
	var ids []string
	for range 5 {
		id := r.approvedReturn(r.cashOrder("s-time", store.OrderStatusCompleted), "s-time")
		if _, err := refundReturn(t.Context(), r.returns, id); err != nil {
			t.Fatal(err)
		}
		r.loses(id)
		ids = append(ids, id)
	}
	before := map[string]time.Time{}
	for _, ret := range r.wantFlag("s-time", 5, 5).SettledReturns {
		before[ret.ReturnID] = ret.SettledAt
	}
	for _, id := range ids {
		if _, err := r.returns.ReportCashPaid(t.Context(), id, bySeller); err != nil {
			t.Fatal(err)
		}
	}
	for _, ret := range r.wantFlag("s-time", 5, 5).SettledReturns {
		if !ret.SettledAt.Equal(before[ret.ReturnID]) {
			t.Errorf("settled at %v, want %v", ret.SettledAt, before[ret.ReturnID])
		}
	}
}
