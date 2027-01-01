package store_test

import (
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestAnySeriesOfUndosKeepsTheCaps(t *testing.T) {
	r := newUndoRig(t)
	rapid.Check(t, func(rt *rapid.T) {
		ctx := t.Context()
		amount := rapid.Int64Range(0, 100000)
		paid := rapid.Bool().Draw(rt, "paid")
		total, xu, fee, voucher := 1+amount.Draw(rt, "total"), amount.Draw(rt, "xu"), amount.Draw(rt, "fee"), amount.Draw(rt, "voucher")
		o := r.order(paid, func(o *store.Order) {
			o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = total, xu, fee, voucher, voucher
		})
		value := total + xu
		filled := o
		filled.GoodsPaid, filled.ShippingPaid = 0, 0
		filled.FillPaid()
		if filled.GoodsPaid != o.GoodsPaid || filled.ShippingPaid != o.ShippingPaid {
			rt.Fatalf("FillPaid gives goods %d and shipping %d, the database %d and %d", filled.GoodsPaid, filled.ShippingPaid, o.GoodsPaid, o.ShippingPaid)
		}
		var open []string
		var cancelled bool
		if !paid && rapid.Bool().Draw(rt, "completed") {
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, fromPending, "TRK-"+o.ID); err != nil {
				rt.Fatal(err)
			}
			deliver(rt, r.orders, o.ID)
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); err != nil {
				rt.Fatal(err)
			}
		}
		for range rapid.IntRange(1, 10).Draw(rt, "steps") {
			switch rapid.SampledFrom([]string{"claim", "claim", "reject", "decide", "decide", "goodwill", "cancel"}).Draw(rt, "step") {
			case "claim":
				ret, err := requestOnShipped(ctx, r.pool, r.returns, store.OrderReturn{
					OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RefundAmount: rapid.Int64Range(0, value).Draw(rt, "claim"),
				}, 0)
				switch {
				case err == nil:
					_, err := r.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
					if cancelled {
						if !errors.Is(err, store.ErrOrderCancelled) {
							rt.Fatalf("approve on a cancelled order = %v", err)
						}
						continue
					}
					if err != nil {
						rt.Fatal(err)
					}
					open = append(open, ret.ID)
				case errors.Is(err, store.ErrReturnExceedsRemainder), errors.Is(err, store.ErrNoReturnableRemainder), errors.Is(err, store.ErrOrderNotReturnable):
				default:
					rt.Fatal(err)
				}
			case "reject", "decide":
				if len(open) == 0 {
					continue
				}
				id := open[0]
				open = open[1:]
				var err error
				rejected := rapid.Bool().Draw(rt, "rejected")
				if rejected {
					_, err = r.returns.TransitionReturn(ctx, id, store.ReturnStatusApproved, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
				} else {
					_, err = refundReturn(ctx, r.returns, id)
				}
				if cancelled && rejected {
					if !errors.Is(err, store.ErrReturnStatusConflict) {
						rt.Fatalf("reject of a closed claim = %v", err)
					}
				} else if cancelled {
					if !errors.Is(err, store.ErrOrderCancelled) {
						rt.Fatalf("refund on a cancelled order = %v", err)
					}
				} else if err != nil {
					rt.Fatal(err)
				}
			case "goodwill":
				goods := rapid.Int64Range(0, o.GoodsPaid).Draw(rt, "goods")
				shipping := rapid.Int64Range(0, o.ShippingPaid).Draw(rt, "shipping")
				if goods+shipping == 0 {
					continue
				}
				_, err := r.goodwill(o.ID, uid("k"), goods, shipping)
				var left *store.GoodwillLeft
				if err != nil && !errors.As(err, &left) && !errors.Is(err, store.ErrOrderNotRefundable) && !errors.Is(err, store.ErrCancelInstead) {
					rt.Fatal(err)
				}
			case "cancel":
				err := r.cancel(o.ID)
				if err != nil && !errors.Is(err, store.ErrStatusConflict) {
					rt.Fatal(err)
				}
				cancelled = cancelled || err == nil
			}
			if got := r.undone(o.ID); got > value {
				rt.Fatalf("%d of %d are undone", got, value)
			}
		}
		rows, err := r.pool.Query(ctx, `SELECT before_value, value, (SELECT COALESCE(SUM(value), 0) FROM order_undos p WHERE p.order_id = u.order_id AND p.seq < u.seq)
			FROM order_undos u WHERE order_id = $1 ORDER BY seq`, o.ID)
		if err != nil {
			rt.Fatal(err)
		}
		defer rows.Close()
		var last int64
		for rows.Next() {
			var before, v, earlier int64
			if err := rows.Scan(&before, &v, &earlier); err != nil {
				rt.Fatal(err)
			}
			if before != earlier || before < last || before+v > value {
				rt.Fatalf("before %d, value %d after %d undone", before, v, earlier)
			}
			last = before + v
		}
		if err := rows.Err(); err != nil {
			rt.Fatal(err)
		}
	})
}
