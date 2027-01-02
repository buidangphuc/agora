package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const erasedMask = ""

type erasureRig struct {
	t     *testing.T
	pool  *pgxpool.Pool
	owner string
	repo  *store.PostgresOrderRepository
}

func newErasureRig(t *testing.T) *erasureRig {
	t.Helper()
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	return &erasureRig{t: t, pool: pool, owner: db.Owner, repo: store.NewPostgresOrderRepository(pool, newOutbox(t, pool))}
}

func (r *erasureRig) exec(q string, args ...any) {
	r.t.Helper()
	if _, err := r.pool.Exec(context.Background(), q, args...); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *erasureRig) addOrder(id, buyer, seller string, status store.OrderStatus, total int64) {
	r.t.Helper()
	addr, _ := json.Marshal(map[string]any{
		"id": "addr-" + id, "user_id": buyer, "recipient_name": "Nguyễn Văn A", "phone": "0901234567",
		"street": "12 Lê Lợi", "ward_code": "26740", "ward_name": "Phường Sài Gòn", "province_code": 79, "province_name": "Hồ Chí Minh", "is_default": true,
	})
	r.exec(`INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, shipping_address) VALUES ($1,$2,$3,$4,$5,$6::jsonb)`,
		id, buyer, seller, int32(status), total, string(addr))
	r.exec(`INSERT INTO order_items (id, order_id, listing_id, title, quantity, unit_price, position, goods_value) VALUES ($1,$2,'l-1','Áo thun',2,50000,1,100000)`, "it-"+id, id)
}

func (r *erasureRig) addReturn(id, orderID, buyer, seller string, status store.ReturnStatus) {
	r.t.Helper()
	r.exec(`INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status) VALUES ($1,$2,$3,$4,'Hàng bị vỡ',100000,100000,$5)`,
		id, orderID, buyer, seller, int32(status))
}

func (r *erasureRig) addCashUndo(returnID, orderID, state string) {
	r.t.Helper()
	r.exec(`INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value, shipping_value,
			money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at)
		VALUES ('return:' || $1::text, $2, 1, 'return', $1::text, 'seller', 'seller_cash', 0, 1000, 1000, 0, 1000, 0, 0, false, $3, now(), now())`,
		returnID, orderID, state)
}

func (r *erasureRig) addCart(id, user, listing string) {
	r.t.Helper()
	r.exec(`INSERT INTO cart_items (id, user_id, listing_id, unit_price, title, seller_id) VALUES ($1,$2,$3,1000,'Áo','s-x')`, id, user, listing)
}

func (r *erasureRig) text(q string, args ...any) string {
	r.t.Helper()
	var s string
	if err := r.pool.QueryRow(context.Background(), q, args...).Scan(&s); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
	return s
}

func (r *erasureRig) count(q string, args ...any) int {
	r.t.Helper()
	var n int
	if err := r.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (r *erasureRig) addrField(orderID, field string) string {
	return r.text(`SELECT shipping_address->>$2 FROM orders WHERE id = $1`, orderID, field)
}

func (r *erasureRig) keptSnapshot() string {
	return r.text(`SELECT COALESCE(string_agg(x, '|' ORDER BY x), '') FROM (
		SELECT concat_ws(',', o.id, o.buyer_id, o.seller_id, o.status, o.total_amount, o.currency, o.tracking_number,
			(o.shipping_address - 'recipient_name' - 'phone' - 'street' - 'ward_code' - 'ward_name' - 'province_code' - 'province_name')::text) AS x FROM orders o
		UNION ALL SELECT concat_ws(',', i.id, i.order_id, i.listing_id, i.title, i.quantity, i.unit_price) FROM order_items i
		UNION ALL SELECT concat_ws(',', t.id, t.order_id, t.buyer_id, t.seller_id, t.refund_amount, t.status) FROM order_returns t
	) q`)
}

func (r *erasureRig) fullSnapshot() string {
	return r.text(`SELECT COALESCE(string_agg(x, '|' ORDER BY x), '') FROM (
		SELECT row_to_json(o)::text AS x FROM orders o
		UNION ALL SELECT row_to_json(t)::text FROM order_returns t
		UNION ALL SELECT row_to_json(c)::text FROM cart_items c
	) q`)
}

func (r *erasureRig) userSnapshot(user string) string {
	return r.text(`SELECT COALESCE(string_agg(x, '|' ORDER BY x), '') FROM (
		SELECT row_to_json(o)::text AS x FROM orders o WHERE buyer_id = $1
		UNION ALL SELECT row_to_json(t)::text FROM order_returns t WHERE buyer_id = $1
		UNION ALL SELECT row_to_json(c)::text FROM cart_items c WHERE user_id = $1
	) q`, user)
}

func (r *erasureRig) assertMasked(orderID string) {
	r.t.Helper()
	for _, f := range []string{"recipient_name", "phone", "street", "ward_name", "province_name"} {
		if got := r.addrField(orderID, f); got != erasedMask {
			r.t.Fatalf("order %s %s = %q, want %q", orderID, f, got, erasedMask)
		}
	}
	if n := r.count(`SELECT count(*) FROM orders WHERE id = $1 AND shipping_address ?| '{ward_code,province_code}'`, orderID); n != 0 {
		r.t.Fatalf("order %s keeps a unit code", orderID)
	}
}

func (r *erasureRig) assertUnmasked(orderID string) {
	r.t.Helper()
	if got := r.addrField(orderID, "recipient_name"); got != "Nguyễn Văn A" {
		r.t.Fatalf("order %s recipient_name = %q, want unchanged", orderID, got)
	}
	if got := r.addrField(orderID, "phone"); got != "0901234567" {
		r.t.Fatalf("order %s phone = %q, want unchanged", orderID, got)
	}
	if got := r.addrField(orderID, "street"); got != "12 Lê Lợi" {
		r.t.Fatalf("order %s street = %q, want unchanged", orderID, got)
	}
}

func TestEraseUser(t *testing.T) {
	t.Run("ORD-1 buyer contact data is masked and accounting data is kept", func(t *testing.T) {
		r := newErasureRig(t)
		for i := 1; i <= 3; i++ {
			r.addOrder(fmt.Sprintf("o-%d", i), "u-1", "s-1", store.OrderStatusPaid, int64(100000*i))
		}
		r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusPending)
		r.addCart("c-1", "u-1", "l-1")
		r.addCart("c-2", "u-1", "l-2")
		kept := r.keptSnapshot()

		if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
			t.Fatalf("EraseUser: %v", err)
		}

		for i := 1; i <= 3; i++ {
			r.assertMasked(fmt.Sprintf("o-%d", i))
		}
		if n := r.count(`SELECT count(*) FROM orders WHERE buyer_id = 'u-1' AND buyer_erased AND NOT seller_erased`); n != 3 {
			t.Fatalf("orders marked with an erased buyer = %d, want 3", n)
		}
		if got := r.text(`SELECT reason FROM order_returns WHERE id = 'ret-1'`); got != erasedMask {
			t.Fatalf("return reason = %q, want %q", got, erasedMask)
		}
		if n := r.count(`SELECT count(*) FROM cart_items WHERE user_id = 'u-1'`); n != 0 {
			t.Fatalf("cart items = %d, want 0", n)
		}
		if after := r.keptSnapshot(); after != kept {
			t.Fatalf("accounting data changed\nbefore: %s\nafter:  %s", kept, after)
		}
	})

	t.Run("ORD-2 another user's data is untouched", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-u", "u-1", "s-1", store.OrderStatusPaid, 1000)
		r.addOrder("o-w", "w-1", "s-1", store.OrderStatusPaid, 2000)
		r.addReturn("ret-w", "o-w", "w-1", "s-1", store.ReturnStatusPending)
		r.addCart("c-w", "w-1", "l-1")
		before := r.userSnapshot("w-1")

		if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
			t.Fatalf("EraseUser: %v", err)
		}

		r.assertMasked("o-u")
		r.assertUnmasked("o-w")
		if after := r.userSnapshot("w-1"); after != before {
			t.Fatalf("other user's rows changed\nbefore: %s\nafter:  %s", before, after)
		}
	})

	t.Run("ORD-4 a user with no data is a no-op", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-w", "w-1", "s-1", store.OrderStatusPaid, 2000)
		r.addReturn("ret-w", "o-w", "w-1", "s-1", store.ReturnStatusPending)
		r.addCart("c-w", "w-1", "l-1")
		before := r.fullSnapshot()

		if err := r.repo.EraseUser(t.Context(), "nobody"); err != nil {
			t.Fatalf("EraseUser: %v", err)
		}
		if after := r.fullSnapshot(); after != before {
			t.Fatalf("rows changed for a user with no data\nbefore: %s\nafter:  %s", before, after)
		}
	})

	t.Run("ORD-5 a seller's orders keep the buyers' addresses", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-b", "b-1", "u-1", store.OrderStatusPaid, 5000)
		r.addReturn("ret-b", "o-b", "b-1", "u-1", store.ReturnStatusApproved)
		before := r.fullSnapshot()

		if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
			t.Fatalf("EraseUser: %v", err)
		}

		r.assertUnmasked("o-b")
		if got := r.text(`SELECT seller_id FROM orders WHERE id = 'o-b'`); got != "u-1" {
			t.Fatalf("seller_id = %q, want u-1", got)
		}
		if n := r.count(`SELECT count(*) FROM orders WHERE id = 'o-b' AND seller_erased AND NOT buyer_erased`); n != 1 {
			t.Fatal("the order is not marked with an erased seller")
		}
		r.exec(`UPDATE orders SET seller_erased = false WHERE id = 'o-b'`)
		if after := r.fullSnapshot(); after != before {
			t.Fatalf("buyer's rows changed when the seller was erased\nbefore: %s\nafter:  %s", before, after)
		}
	})
}

func TestEraseUserIdempotent(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusPaid, 1000)
	r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusPending)
	r.addCart("c-1", "u-1", "l-1")
	if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
		t.Fatalf("first EraseUser: %v", err)
	}
	first := r.fullSnapshot()
	for i := 0; i < 2; i++ {
		if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
			t.Fatalf("repeat EraseUser %d: %v", i, err)
		}
	}
	if again := r.fullSnapshot(); again != first {
		t.Fatalf("ORD-3 repeated erasure changed rows\nfirst: %s\nagain: %s", first, again)
	}
}

func TestEraseUserRollsBack(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusPaid, 1000)
	r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusPending)
	r.addCart("c-1", "u-1", "l-1")

	owner := openPool(t, r.owner)
	mustExec(t, owner, `CREATE FUNCTION fail_cart_erase() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected commit failure'; END $$`)
	mustExec(t, owner, `CREATE CONSTRAINT TRIGGER fail_cart_erase AFTER DELETE ON cart_items DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_cart_erase()`)

	if err := r.repo.EraseUser(t.Context(), "u-1"); err == nil {
		t.Fatal("ORD-7 EraseUser succeeded despite the injected failure")
	}
	r.assertUnmasked("o-1")
	if got := r.text(`SELECT reason FROM order_returns WHERE id = 'ret-1'`); got != "Hàng bị vỡ" {
		t.Fatalf("ORD-7 return reason = %q after rollback, want unchanged", got)
	}
	if n := r.count(`SELECT count(*) FROM cart_items WHERE user_id = 'u-1'`); n != 1 {
		t.Fatalf("ORD-7 cart items = %d after rollback, want 1", n)
	}

	mustExec(t, owner, `DROP TRIGGER fail_cart_erase ON cart_items`)
	if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
		t.Fatalf("ORD-7 retry after recovery: %v", err)
	}
	r.assertMasked("o-1")
	if n := r.count(`SELECT count(*) FROM cart_items WHERE user_id = 'u-1'`); n != 0 {
		t.Fatalf("ORD-7 cart items = %d after retry, want 0", n)
	}
}

func TestUserObligationsOfReturnEndings(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusCompleted, 1)
	r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusApproved)
	want := func(when string, buyer, seller int32) {
		t.Helper()
		for user, open := range map[string]int32{"u-1": buyer, "s-1": seller} {
			got, err := r.repo.UserObligations(t.Context(), user)
			if err != nil {
				t.Fatal(err)
			}
			if got != (store.UserObligations{OpenReturns: open}) {
				t.Fatalf("%s: %s has %+v, want only %d open returns", when, user, got, open)
			}
		}
	}
	want("approved cash return", 0, 1)
	r.exec(`UPDATE order_returns SET status = 1`)
	want("pending cash return", 1, 1)
	r.exec(`UPDATE order_returns SET status = 6, status_changed_at = now() - interval '8 days'`)
	want("settled outside long ago", 0, 0)
	r.exec(`UPDATE order_returns SET status = 2`)
	r.exec(`UPDATE orders SET paid_at = now()`)
	want("approved online return", 1, 1)
}

func TestUserObligationsCounts(t *testing.T) {
	t.Run("OBL-1 open orders and returns are counted", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-1", "u-1", "s-1", store.OrderStatusPending, 1)
		r.addOrder("o-2", "u-1", "s-1", store.OrderStatusPending, 1)
		r.addOrder("o-3", "u-1", "s-1", store.OrderStatusShipped, 1)
		r.addOrder("o-4", "b-1", "u-1", store.OrderStatusPaid, 1)
		r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusPending)
		got, err := r.repo.UserObligations(t.Context(), "u-1")
		if err != nil {
			t.Fatalf("UserObligations: %v", err)
		}
		if got.OpenBuyerOrders != 3 || got.OpenSellerOrders != 1 || got.OpenReturns != 1 {
			t.Fatalf("got %+v, want buyer 3 seller 1 returns 1", got)
		}
	})

	t.Run("OBL-2 closed orders and returns are not counted", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-1", "u-1", "s-1", store.OrderStatusCompleted, 1)
		r.addOrder("o-2", "u-1", "s-1", store.OrderStatusCancelled, 1)
		r.addOrder("o-3", "b-1", "u-1", store.OrderStatusCompleted, 1)
		r.addOrder("o-4", "b-1", "u-1", store.OrderStatusCancelled, 1)
		r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusRejected)
		r.addReturn("ret-2", "o-2", "u-1", "s-1", store.ReturnStatusRefundDecided)
		r.addReturn("ret-3", "o-1", "u-1", "s-1", store.ReturnStatusRefundDecided)
		got, err := r.repo.UserObligations(t.Context(), "u-1")
		if err != nil {
			t.Fatalf("UserObligations: %v", err)
		}
		if got.OpenBuyerOrders != 0 || got.OpenSellerOrders != 0 || got.OpenReturns != 0 {
			t.Fatalf("got %+v, want all zero", got)
		}
	})

	t.Run("OBL-3 a user with no data reads zeros", func(t *testing.T) {
		r := newErasureRig(t)
		got, err := r.repo.UserObligations(t.Context(), "nobody")
		if err != nil {
			t.Fatalf("UserObligations: %v", err)
		}
		if got != (store.UserObligations{}) {
			t.Fatalf("got %+v, want zero value", got)
		}
	})

	t.Run("OBL-4 a return counts for both parties", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-1", "u-1", "v-1", store.OrderStatusCompleted, 1)
		r.exec(`UPDATE orders SET paid_at = now()`)
		r.addReturn("ret-1", "o-1", "u-1", "v-1", store.ReturnStatusApproved)
		for _, id := range []string{"u-1", "v-1"} {
			got, err := r.repo.UserObligations(t.Context(), id)
			if err != nil {
				t.Fatalf("UserObligations(%s): %v", id, err)
			}
			if got.OpenReturns != 1 {
				t.Fatalf("%s open_returns = %d, want 1", id, got.OpenReturns)
			}
		}
	})

	t.Run("OBL-5 another user's orders are not counted", func(t *testing.T) {
		r := newErasureRig(t)
		r.addOrder("o-u", "u-1", "s-1", store.OrderStatusPaid, 1)
		for i := 1; i <= 4; i++ {
			r.addOrder(fmt.Sprintf("o-w%d", i), "w-1", "s-1", store.OrderStatusPending, 1)
		}
		got, err := r.repo.UserObligations(t.Context(), "u-1")
		if err != nil {
			t.Fatalf("UserObligations: %v", err)
		}
		if got.OpenBuyerOrders != 1 {
			t.Fatalf("open_buyer_orders = %d, want 1", got.OpenBuyerOrders)
		}
	})
}

func TestEraseUserMasksTheNoteOfAClosedCash(t *testing.T) {
	for name, erased := range map[string]string{"the buyer": "u-1", "the seller": "s-1"} {
		t.Run(name, func(t *testing.T) {
			r := newErasureRig(t)
			for _, o := range []struct{ id, ret, buyer, seller, note string }{
				{"o-1", "ret-1", "u-1", "s-1", "Người mua nói đã nhận, số 0901234567"},
				{"o-2", "ret-2", "b-2", "s-2", "không liên quan"},
				{"o-3", "ret-3", "u-1", "s-1", ""},
			} {
				r.addOrder(o.id, o.buyer, o.seller, store.OrderStatusCompleted, 1000)
				r.addReturn(o.ret, o.id, o.buyer, o.seller, store.ReturnStatusRefundDecided)
				r.addCashUndo(o.ret, o.id, "cash_closed")
				r.exec(`UPDATE order_undos SET cash_close_note = $2 WHERE return_id = $1`, o.ret, o.note)
			}
			const kept = `SELECT string_agg(concat_ws('|', id, money_state, money, value, money_state_at), ',' ORDER BY id) FROM order_undos`
			before := r.text(kept)

			if err := r.repo.EraseUser(t.Context(), erased); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}

			for returnID, want := range map[string]string{"ret-1": erasedMask, "ret-2": "không liên quan", "ret-3": ""} {
				if got := r.text(`SELECT cash_close_note FROM order_undos WHERE return_id = $1`, returnID); got != want {
					t.Errorf("note of %s = %q, want %q", returnID, got, want)
				}
			}
			if after := r.text(kept); after != before {
				t.Fatalf("undos changed\nbefore: %s\nafter:  %s", before, after)
			}
		})
	}
}

func TestEraseUserMasksTheNoteOfAGoodwillRefund(t *testing.T) {
	for name, erased := range map[string]string{"the buyer": "u-1", "the seller": "s-1"} {
		t.Run(name, func(t *testing.T) {
			r := newErasureRig(t)
			for _, o := range []struct{ id, buyer, seller, note string }{
				{"o-1", "u-1", "s-1", "gọi số 0901234567"},
				{"o-2", "b-2", "s-2", "không liên quan"},
			} {
				r.addOrder(o.id, o.buyer, o.seller, store.OrderStatusCompleted, 1000)
				r.exec(`INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
						money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, note)
					VALUES ('rpc:' || $1::text, $1, 1, 'goodwill', 'staff', 'provider', 0, 100, 100, 0, 100, 0, 0, false, 'to_send', now(), now(), $2)`, o.id, o.note)
			}
			const kept = `SELECT string_agg(concat_ws('|', id, money_state, money, value), ',' ORDER BY id) FROM order_undos`
			before := r.text(kept)

			if err := r.repo.EraseUser(t.Context(), erased); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}

			for orderID, want := range map[string]string{"o-1": erasedMask, "o-2": "không liên quan"} {
				if got := r.text(`SELECT note FROM order_undos WHERE order_id = $1`, orderID); got != want {
					t.Errorf("note of %s = %q, want %q", orderID, got, want)
				}
			}
			if after := r.text(kept); after != before {
				t.Fatalf("undos changed: %s, was %s", after, before)
			}
		})
	}
}

func (r *erasureRig) addHold(id, returnID, orderID, state string) {
	r.t.Helper()
	reason, note, closed := "", "", false
	if state == "closed" {
		reason, note, closed = "closed_by_staff", "gọi số 0901234567", true
	}
	r.exec(`INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, confirmed_at, closed_at, close_reason, close_note, award_goods, award_shipping)
		VALUES ($1, $2, $3, now(), now(), CASE WHEN $4 THEN now() END, CASE WHEN $5 THEN now() END, $6, $7, 1000, 0)`,
		id, returnID, orderID, state == "confirmed", closed, reason, note)
}

func TestADisputedReturnIsAnObligationOfBoth(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusCompleted, 1000)
	r.addReturn("ret-rejected", "o-1", "u-1", "s-1", store.ReturnStatusRejected)
	r.addOrder("o-2", "u-1", "s-1", store.OrderStatusCompleted, 1000)
	r.addReturn("ret-cash", "o-2", "u-1", "s-1", store.ReturnStatusRefundDecided)
	r.addCashUndo("ret-cash", "o-2", "seller_says_paid")
	r.addHold("d-1", "ret-rejected", "o-1", "confirmed")
	r.addHold("d-2", "ret-cash", "o-2", "unconfirmed")
	want := func(returns int32) {
		t.Helper()
		for _, user := range []string{"u-1", "s-1"} {
			got, err := r.repo.UserObligations(t.Context(), user)
			if err != nil {
				t.Fatal(err)
			}
			if got.OpenReturns != returns {
				t.Fatalf("%s has %d open returns, want %d", user, got.OpenReturns, returns)
			}
		}
	}
	want(2)

	r.exec(`UPDATE orders SET status = $1 WHERE id = 'o-1'`, int32(store.OrderStatusCancelled))
	want(2)

	r.exec(`UPDATE order_dispute_holds SET closed_at = now(), close_reason = 'ruled_for_seller'`)
	r.exec(`UPDATE order_undos SET money_state = 'cash_done'`)
	want(0)
}

func TestEraseUserMasksTheNoteOfAClosedHold(t *testing.T) {
	for name, erased := range map[string]string{"the buyer": "u-1", "the seller": "s-1"} {
		t.Run(name, func(t *testing.T) {
			r := newErasureRig(t)
			for _, o := range []struct{ id, ret, hold, state, buyer, seller string }{
				{"o-1", "ret-1", "d-1", "closed", "u-1", "s-1"},
				{"o-2", "ret-2", "d-2", "closed", "b-2", "s-2"},
				{"o-3", "ret-3", "d-3", "confirmed", "u-1", "s-1"},
			} {
				r.addOrder(o.id, o.buyer, o.seller, store.OrderStatusCompleted, 1000)
				r.addReturn(o.ret, o.id, o.buyer, o.seller, store.ReturnStatusRejected)
				r.addHold(o.hold, o.ret, o.id, o.state)
			}
			const kept = `SELECT string_agg(concat_ws('|', dispute_id, opened_at, asked_at, confirmed_at, closed_at, close_reason), ',' ORDER BY dispute_id) FROM order_dispute_holds`
			before := r.text(kept)

			if err := r.repo.EraseUser(t.Context(), erased); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}

			for hold, want := range map[string]string{"d-1": erasedMask, "d-2": "gọi số 0901234567", "d-3": ""} {
				if got := r.text(`SELECT close_note FROM order_dispute_holds WHERE dispute_id = $1`, hold); got != want {
					t.Errorf("note of %s = %q, want %q", hold, got, want)
				}
			}
			if after := r.text(kept); after != before {
				t.Fatalf("holds changed\nbefore: %s\nafter:  %s", before, after)
			}
		})
	}
}

func TestStaffEndTheRuledCashOfAnErasedBuyer(t *testing.T) {
	r := newToldRig(t)
	o, u := r.cashUndo()
	mustExec(t, r.pool, `UPDATE orders SET status = 4, delivered_at = now() WHERE id = $1`, o.ID)
	mustExec(t, r.pool, `UPDATE order_undos SET money_state = 'seller_owes_ruled', money_state_at = now(), booking_state = 'booked' WHERE id = $1`, u.ID)
	want := func(user string, w store.UserObligations) {
		t.Helper()
		got, err := r.orders.UserObligations(t.Context(), user)
		if err != nil || got != w {
			t.Fatalf("obligations = %+v, %v, want %+v", got, err, w)
		}
	}
	queued := func() bool {
		t.Helper()
		rows, err := r.orders.ListUndoWork(t.Context(), orderv1.UndoQueue_UNDO_QUEUE_OWES_RULED, nil, 100, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(rows, func(w store.WorkRow) bool { return w.ID == u.ID })
	}
	want(o.BuyerID, store.UserObligations{})
	if err := r.orders.EraseUser(t.Context(), o.BuyerID); err != nil {
		t.Fatal(err)
	}
	want(o.BuyerID, store.UserObligations{})
	want(o.SellerID, store.UserObligations{OpenReturns: 1})
	if !queued() {
		t.Fatal("the cash left OWES_RULED before the close")
	}
	before := len(r.progressed(o.ID))
	ret, err := r.returns.CloseCash(t.Context(), u.ReturnID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "n", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF})
	if err != nil || ret.Undo.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED {
		t.Fatalf("closed = %+v, %v", ret.Undo, err)
	}
	if got := r.progressed(o.ID)[before:]; len(got) != 1 || !got[0].GetBuyerErased() {
		t.Fatalf("events = %v", got)
	}
	if queued() {
		t.Fatal("the closed cash is still in OWES_RULED")
	}
	want(o.SellerID, store.UserObligations{})
}

func TestUserObligationsCountOpenRefunds(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "v-1", store.OrderStatusCompleted, 1)
	for i, state := range []struct{ booking, code, money string }{
		{"waiting", "", "to_send"},
		{"refused", "above_payment", "to_send"},
		{"booked", "", "on_the_way"},
		{"booked", "", "stuck"},
		{"booked", "", "paid"},
	} {
		r.exec(fmt.Sprintf(`INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
				money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, booking_state, answer_code, note)
			VALUES ('rpc:%[1]d', 'o-1', %[1]d, 'goodwill', 'staff', 'provider', 0, 1, 1, 0, 1, 0, 0, false, '%[2]s', now(), now(), '%[3]s', '%[4]s', 'n')`,
			i+1, state.money, state.booking, state.code))
	}
	for user, want := range map[string]int32{"u-1": 4, "v-1": 2, "nobody": 0} {
		got, err := r.repo.UserObligations(t.Context(), user)
		if err != nil {
			t.Fatal(err)
		}
		if got != (store.UserObligations{OpenRefunds: want}) {
			t.Fatalf("%s has %+v, want %d open refunds and nothing else", user, got, want)
		}
	}
}

func TestAReturnOfACancelledOrderIsNoObligation(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusCancelled, 1)
	r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusPending)
	r.addReturn("ret-2", "o-1", "u-1", "s-1", store.ReturnStatusApproved)
	for _, user := range []string{"u-1", "s-1"} {
		got, err := r.repo.UserObligations(t.Context(), user)
		if err != nil {
			t.Fatal(err)
		}
		if got != (store.UserObligations{}) {
			t.Fatalf("%s has %+v, want nothing", user, got)
		}
	}
}
