package settlement_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func returnsClosedRecord(t *testing.T, orderID, sellerID string) rec {
	t.Helper()
	return rec{Key: orderID, Value: envelope(t, settlement.OrderReturnsClosedEventType, "order-returns-closed:"+orderID, &orderv1.OrderReturnsClosed{
		OrderId: orderID, SellerId: sellerID, ClosedAt: timestamppb.Now(),
	})}
}

func TestAReleaseBeforeTheCreditCounts(t *testing.T) {
	r := newXuRig(t)
	r.handle(returnsClosedRecord(t, "cod", "seller-cod"), completedRecord(t, "cod", false, 50000, 40000, 10000))
	funds, err := r.ledger.SellerFunds(context.Background(), []string{"seller-cod"})
	if err != nil {
		t.Fatal(err)
	}
	if got := funds["seller-cod"]; got.Held != 0 || got.Withdrawable != 50000 {
		t.Fatalf("funds = %+v, want 50000 to withdraw", got)
	}
}

func TestARepeatedReleaseChangesNothing(t *testing.T) {
	r := newXuRig(t)
	released := returnsClosedRecord(t, "o", "seller-o")
	r.handle(released, released)
	if n := r.count(`SELECT count(*) FROM released_orders WHERE order_id = 'o' AND seller_id = 'seller-o'`); n != 1 {
		t.Fatalf("%d releases are stored, want 1", n)
	}
	for name, bad := range map[string]rec{
		"no order":  returnsClosedRecord(t, "", "seller-o"),
		"no seller": returnsClosedRecord(t, "o2", ""),
	} {
		if err := r.h.Handle(context.Background(), toRecord(bad)); !isPermanent(err) {
			t.Errorf("%s: %v, want a permanent error", name, err)
		}
	}
}
