package store_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func acceptedPairs(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile("../../../../../contracts/testdata/return-asks.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Kind, Reason string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, r := range rows {
		out[r.Kind+"/"+r.Reason] = true
	}
	return out
}

func claimInput(goods, shipping int64, lines ...int64) store.UndoInput {
	now := time.Now()
	o := store.Order{
		ID: "o1", BuyerID: "b1", SellerID: "s1", Status: store.OrderStatusShipped, DeliveredAt: &now, PaidAt: &now,
		TotalAmount: goods + shipping, ItemsSubtotal: goods, ShippingFee: shipping, GoodsPaid: goods, ShippingPaid: shipping,
	}
	for i, value := range lines {
		o.Items = append(o.Items, store.OrderItem{ID: string(rune('a' + i)), Quantity: 1, UnitPrice: value, GoodsValue: value})
	}
	return store.UndoInput{Order: o}
}

func TestEveryClaimFollowsTheTable(t *testing.T) {
	pairs := acceptedPairs(t)
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	states := map[string]struct {
		change func(*store.Order)
		want   error
	}{
		"pending":               {func(o *store.Order) { o.Status = store.OrderStatusPending }, store.ErrOrderNotReturnable},
		"paid":                  {func(o *store.Order) { o.Status = store.OrderStatusPaid }, store.ErrOrderNotReturnable},
		"cancelled":             {func(o *store.Order) { o.Status = store.OrderStatusCancelled }, store.ErrOrderNotReturnable},
		"shipped, no delivery":  {func(o *store.Order) { o.DeliveredAt = nil }, store.ErrOrderNotDelivered},
		"delivered":             {func(*store.Order) {}, nil},
		"completed in window":   {func(o *store.Order) { o.Status, o.ReturnWindowEndsAt = store.OrderStatusCompleted, &future }, nil},
		"completed past window": {func(o *store.Order) { o.Status, o.ReturnWindowEndsAt = store.OrderStatusCompleted, &past }, store.ErrReturnWindowClosed},
		"returns closed":        {func(o *store.Order) { o.ReturnsClosedAt = &past }, store.ErrReturnWindowClosed},
	}
	payments := []string{"online", "cash", "vouchers paid all goods"}
	kinds := []orderv1.ReturnKind{orderv1.ReturnKind_RETURN_KIND_GOODS, orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY}
	cases := 0
	for stateName, state := range states {
		for _, payment := range payments {
			for _, kind := range kinds {
				for number := range orderv1.ReturnReason_name {
					cases++
					reason := orderv1.ReturnReason(number)
					in := claimInput(1000, 100, 600, 400)
					if payment == "cash" {
						in.Order.PaidAt = nil
					}
					if payment == "vouchers paid all goods" {
						in = claimInput(0, 100, 0, 0)
					}
					state.change(&in.Order)
					ask := store.ClaimAsk{Kind: kind, Reason: reason, Note: "n", Key: "k"}
					if kind == orderv1.ReturnKind_RETURN_KIND_GOODS {
						ask.Lines = []store.ClaimLine{{ItemID: "a", Quantity: 1}, {ItemID: "b", Quantity: 1}}
					} else {
						ask.Amount = 500
					}
					name := stateName + "/" + payment + "/" + kind.String() + "/" + reason.String()
					err := ask.CheckRequest()
					pair := kind.String()[len("RETURN_KIND_"):] + "/" + reason.String()[len("RETURN_REASON_"):]
					if !pairs[pair] {
						if !errors.Is(err, store.ErrInvalidClaim) {
							t.Errorf("%s: check = %v", name, err)
						}
						continue
					}
					if err != nil {
						t.Errorf("%s: check = %v", name, err)
						continue
					}
					claim, err := store.PlanClaim(in, ask, now)
					want := state.want
					if want == nil && payment == "vouchers paid all goods" && kind == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY {
						want = store.ErrNoReturnableRemainder
					}
					if !errors.Is(err, want) || (want == nil) != (err == nil) {
						t.Errorf("%s: claim = %v, want %v", name, err, want)
						continue
					}
					if err != nil {
						continue
					}
					goods, shipping := int64(500), int64(0)
					if kind == orderv1.ReturnKind_RETURN_KIND_GOODS {
						goods = in.Order.GoodsPaid
						if !store.BuyersFault(reason) {
							shipping = 100
						}
					}
					if claim.GoodsAmount != goods || claim.ShippingAmount != shipping || claim.RefundAmount != goods+shipping || claim.Kind != kind {
						t.Errorf("%s: claim = %+v, want goods %d and shipping %d", name, claim, goods, shipping)
					}
				}
			}
		}
	}
	if cases != 336 {
		t.Fatalf("%d cases, want 336", cases)
	}
}

func TestTheContentOfAClaimIsChecked(t *testing.T) {
	good := store.ClaimAsk{
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, Reason: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
		Lines: []store.ClaimLine{{ItemID: "a", Quantity: 1}}, Key: "k.1:_-A",
	}
	if err := good.CheckRequest(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*store.ClaimAsk){
		"no kind":          func(a *store.ClaimAsk) { a.Kind = 0 },
		"goods and amount": func(a *store.ClaimAsk) { a.Amount = 1 },
		"no lines":         func(a *store.ClaimAsk) { a.Lines = nil },
		"line twice":       func(a *store.ClaimAsk) { a.Lines = append(a.Lines, a.Lines[0]) },
		"quantity 0":       func(a *store.ClaimAsk) { a.Lines = []store.ClaimLine{{ItemID: "a"}} },
		"201 lines": func(a *store.ClaimAsk) {
			a.Lines = nil
			for i := range 201 {
				a.Lines = append(a.Lines, store.ClaimLine{ItemID: uid(string(rune('a' + i%26))), Quantity: 1})
			}
		},
		"money and lines":    func(a *store.ClaimAsk) { a.Kind, a.Amount = orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, 1 },
		"money of 0":         func(a *store.ClaimAsk) { a.Kind, a.Lines = orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, nil },
		"long note":          func(a *store.ClaimAsk) { a.Note = string(make([]rune, 501)) },
		"other without note": func(a *store.ClaimAsk) { a.Reason = orderv1.ReturnReason_RETURN_REASON_OTHER },
		"no key":             func(a *store.ClaimAsk) { a.Key = "" },
		"long key":           func(a *store.ClaimAsk) { a.Key = string(make([]byte, 65)) },
		"key with a space":   func(a *store.ClaimAsk) { a.Key = "a b" },
	} {
		ask := good
		ask.Lines = append([]store.ClaimLine(nil), good.Lines...)
		change(&ask)
		if err := ask.CheckRequest(); !errors.Is(err, store.ErrInvalidClaim) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
