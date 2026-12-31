package settlement_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

func completedRecord(t *testing.T, orderID string, online bool, cash, xu, platform int64) rec {
	t.Helper()
	return rec{Key: orderID, Value: envelope(t, settlement.OrderCompletedEventType, "completed-"+orderID, &orderv1.OrderCompleted{
		OrderId: orderID, BuyerId: "buyer", SellerId: "seller-" + orderID, TotalAmount: cash, Currency: "VND",
		PaidOnline: online, XuAmount: xu, PlatformDiscountAmount: platform, CompletedAt: timestamppb.Now(),
	})}
}

func reversedRecord(t *testing.T, orderID, returnID string, xu, platform int64) rec {
	t.Helper()
	return undoOf(t, orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, &orderv1.UndoDecided{
		OrderId: orderID, ReturnId: returnID, SellerId: "seller-" + orderID, Value: xu, Xu: xu, GoodsValue: xu, AskedValue: xu,
		GoodsPaid: xu, GoodsUndone: xu, PlatformVoucher: platform,
	})
}

func TestACompletedCodOrderCreditsItsShareOnce(t *testing.T) {
	r := newXuRig(t)
	completed := completedRecord(t, "cod", false, 50000, 40000, 10000)
	r.handle(completed, completed, completedRecord(t, "cash", false, 100000, 0, 0), completedRecord(t, "online", true, 60000, 40000, 0))
	r.wantSums("seller-cod", map[string]int64{store.LedgerTypeCodPlatformShare: 50000})
	r.wantSums("seller-cash", nil)
	r.wantSums("seller-online", nil)
	if n := r.count(`SELECT count(*) FROM cod_sales WHERE cash_amount IN (50000, 100000)`); n != 2 {
		t.Errorf("%d cash sales are stored, want 2", n)
	}
	if n := r.count(`SELECT count(*) FROM wallet_ledger WHERE reference_id = 'cod'`); n != 1 {
		t.Errorf("%d entries refer to the order, want 1", n)
	}
	if n := r.count(`SELECT count(*) FROM payment_transactions`); n != 0 {
		t.Errorf("%d payments, want 0", n)
	}
	for name, bad := range map[string]rec{
		"no order":          completedRecord(t, "", false, 0, 1, 0),
		"negative xu":       completedRecord(t, "bad", false, 0, -1, 5),
		"no return":         reversedRecord(t, "cod", "", 1, 0),
		"reversal of an id": reversedRecord(t, "", "r", 1, 0),
	} {
		if err := r.h.Handle(context.Background(), toRecord(bad)); !isPermanent(err) {
			t.Errorf("%s: %v, want a permanent error", name, err)
		}
	}
	if err := r.h.Handle(context.Background(), toRecord(reversedRecord(t, "cod", "r", 0, 0))); err != nil {
		t.Errorf("reversal of zero: %v, want nothing to book", err)
	}
	r.wantSums("seller-cod", map[string]int64{store.LedgerTypeCodPlatformShare: 50000})
}

func TestCompletionAndReversalsCommute(t *testing.T) {
	r := newXuRig(t)
	for name, order := range map[string][3]int{
		"abc": {0, 1, 2}, "acb": {0, 2, 1}, "bac": {1, 0, 2}, "bca": {1, 2, 0}, "cab": {2, 0, 1}, "cba": {2, 1, 0},
	} {
		events := []rec{completedRecord(t, name, false, 50000, 40000, 10000), reversedRecord(t, name, name+"-1", 16000, 4000), reversedRecord(t, name, name+"-2", 24000, 6000)}
		for _, i := range order {
			r.handle(events[i], events[i])
		}
		r.wantSums("seller-"+name, map[string]int64{store.LedgerTypeCodPlatformShare: 50000, store.LedgerTypeCodShareReversal: -50000})
	}
	r.handle(reversedRecord(t, "open", "open-1", 16000, 4000))
	r.wantSums("seller-open", nil)
	if n := r.count(`SELECT count(*) FROM cod_share_reversals WHERE order_id = 'open'`); n != 1 {
		t.Errorf("%d reversals are stored for an open order, want 1", n)
	}
}

func TestAPlatformShareIsHeldUntilTheReturnsAreClosed(t *testing.T) {
	r := newXuRig(t)
	r.handle(completedRecord(t, "cod", false, 50000, 40000, 10000), reversedRecord(t, "cod", "r1", 16000, 4000))
	funds := func() store.Withdrawal {
		got, err := r.ledger.SellerFunds(context.Background(), []string{"seller-cod"})
		if err != nil {
			t.Fatal(err)
		}
		return got["seller-cod"]
	}
	if got := funds(); got.Balance != 30000 || got.Held != 30000 || got.Withdrawable != 0 {
		t.Errorf("before the release: %+v, want 30000 held", got)
	}
	debit := store.LedgerEntry{SellerID: "seller-cod", Type: store.LedgerTypePayout, Amount: -1, Status: store.LedgerStatusPending}
	if _, err := r.ledger.AppendDebit(context.Background(), debit); !errors.Is(err, store.ErrFundsOnHold) {
		t.Errorf("a payout of held money: %v, want ErrFundsOnHold", err)
	}
	r.handle(returnsClosedRecord(t, "cod", "seller-cod"))
	if got := funds(); got.Held != 0 || got.Withdrawable != 30000 {
		t.Errorf("after the release: %+v, want 30000 to withdraw", got)
	}
	r.handle(reversedRecord(t, "cod", "r2", 24000, 6000))
	if got := funds(); got.Balance != 0 || got.Held != 0 {
		t.Errorf("after the whole return: %+v, want nothing", got)
	}
}

func TestEveryCodEndingGivesTheSellerTheRightShare(t *testing.T) {
	r := newXuRig(t)
	reversal := func(id, returnID string, s sale, before, amount int64) rec {
		value := s.money + s.xu
		xu := undocalc.Share(s.xu, before+amount, value) - undocalc.Share(s.xu, before, value)
		platform := undocalc.Share(s.platform, before+amount, value) - undocalc.Share(s.platform, before, value)
		return reversedRecord(t, id, returnID, xu, platform)
	}
	kinds := map[string]sale{"cash": {money: 100000}, "xu": {money: 60000, xu: 40000}, "both": {money: 53001, xu: 36998, platform: 10001}}
	endings := map[string]struct {
		run  func(id string, s sale)
		kept func(s sale) int64
	}{
		"cancelled": {func(id string, s sale) {
			r.handle(cancelledRecord(t, id, orderv1.OrderStatus_ORDER_STATUS_PENDING, s.money))
		}, func(sale) int64 { return 0 }},
		"completed": {func(id string, s sale) {
			r.handle(completedRecord(t, id, false, s.money, s.xu, s.platform))
		}, func(s sale) int64 { return s.xu + s.platform }},
		"returned-early": {func(id string, s sale) {
			r.handle(reversal(id, id+"-1", s, 0, s.money+s.xu), completedRecord(t, id, false, s.money, s.xu, s.platform))
		}, func(sale) int64 { return 0 }},
		"returned-late": {func(id string, s sale) {
			r.handle(completedRecord(t, id, false, s.money, s.xu, s.platform), reversal(id, id+"-1", s, 0, s.money+s.xu))
		}, func(sale) int64 { return 0 }},
		"returned-in-parts": {func(id string, s sale) {
			r.handle(reversal(id, id+"-1", s, 0, 12345), completedRecord(t, id, false, s.money, s.xu, s.platform), reversal(id, id+"-2", s, 12345, s.money+s.xu-12345))
		}, func(sale) int64 { return 0 }},
	}
	for ending, e := range endings {
		for kind, s := range kinds {
			if kind == "cash" && ending != "cancelled" && ending != "completed" {
				continue
			}
			id := kind + "-" + ending
			e.run(id, s)
			if got, want := r.net("seller-"+id), e.kept(s); got != want {
				t.Errorf("%s, %s: the seller has %d, want %d", kind, ending, got, want)
			}
		}
	}
	r.wantSums("seller-both-cancelled", nil)
}
