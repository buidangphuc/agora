package store_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var everyKind = []books.Kind{
	books.KindSale, books.KindCodSale, books.KindUndo, books.KindCodUndo, books.KindCompensation,
	books.KindCompensationCash, books.KindCompensationBack, books.KindPayout, books.KindPayoutBack, books.KindFee,
	books.KindPayoutUnclaimed, books.KindAdjustment, books.KindRepayment, books.KindWriteOff,
}

var everyAccount = []books.Account{
	books.Seller, books.BuyerMoney, books.Bank, books.Commission, books.XuCost, books.VoucherCost, books.Fee, books.Compensation, books.Adjustment,
}

var kindsWithoutALine = []books.Kind{books.KindPayoutUnclaimed}

// randomBatch is a batch of the kind for the seller, as books builds it.
func randomBatch(t *testing.T, r *rand.Rand, kind books.Kind, seller string, n int) books.Batch {
	t.Helper()
	id, order := fmt.Sprintf("%s-%d", seller, n), fmt.Sprintf("o-%s-%d", seller, n)
	money, xu, voucher := 1000+r.Int64N(100000), r.Int64N(5000), r.Int64N(5000)
	undo := books.Undo{
		ID: "rpc:" + id, OrderID: order, SellerID: seller, Money: money, Xu: xu, Voucher: voucher,
		Goods: money + xu, GoodsPaid: money + xu, GoodsUndone: money + xu,
	}
	var b books.Batch
	ok := true
	switch kind {
	case books.KindSale:
		b, ok = books.Sale{OrderID: order, SellerID: seller, Money: money, Xu: xu, Voucher: voucher, Commission: money / 20, RateBps: 500}.Batch()
	case books.KindCodSale:
		b, ok = books.Sale{OrderID: order, SellerID: seller, Xu: xu + 1, Voucher: voucher, Cash: true}.Batch()
	case books.KindUndo:
		undo.Channel = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
		b, ok = undo.Batch(money / 20)
	case books.KindCodUndo:
		undo.Channel, undo.Xu = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, xu+1
		b, ok = undo.Batch(0)
	case books.KindCompensation:
		b, ok = undo.Compensation(money)
	case books.KindCompensationCash:
		b, ok = undo.CompensationCash()
	case books.KindCompensationBack:
		b, ok = undo.CompensationBack(money)
	case books.KindPayout:
		b = books.PayoutBatch(id, seller, money)
	case books.KindPayoutBack:
		b = books.PayoutBackBatch(id, seller, money)
	case books.KindFee:
		b = books.FeeBatch(seller, id, money)
	case books.KindPayoutUnclaimed:
		b = books.PayoutUnclaimedBatch(id, seller, money)
	case books.KindAdjustment:
		b = books.CorrectionBatch(kind, id, seller, order, money-50000)
	case books.KindRepayment, books.KindWriteOff:
		b = books.CorrectionBatch(kind, id, seller, "", money)
	}
	if !ok || b.Kind != kind {
		t.Fatalf("no batch of kind %s", kind)
	}
	return b
}

func TestTheLinesAddUpToTheBalance(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		r := rand.New(rand.NewPCG(7, 11))
		sellers := []string{"s", "u"}
		total := map[string]int64{}
		touched := map[books.Kind]map[books.Account]bool{}
		for n := range 60 {
			seller := sellers[r.IntN(2)]
			kind := everyKind[n%len(everyKind)]
			b := randomBatch(t, r, kind, seller, n)
			book(t, s, b)
			for _, l := range b.Lines {
				if touched[kind] == nil {
					touched[kind] = map[books.Account]bool{}
				}
				touched[kind][l.Account] = true
				if l.Account == books.Seller {
					total[seller] += l.Amount
				}
			}
		}
		for _, seller := range sellers {
			var sum int64
			seen := map[string]bool{}
			for offset := 0; ; offset += 7 {
				page, count, err := s.ledger.ListEntries(ctx, seller, offset, 7)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range page {
					if e.SellerID != seller || seen[e.ID] {
						t.Fatalf("line %+v of %s is of another seller or twice", e, seller)
					}
					seen[e.ID] = true
					sum += e.Amount
				}
				if offset+len(page) >= int(count) || len(page) == 0 {
					if int(count) != len(seen) {
						t.Fatalf("total %d, listed %d", count, len(seen))
					}
					break
				}
			}
			balance, err := s.ledger.Balance(ctx, seller)
			if err != nil || sum != total[seller] || balance != total[seller] {
				t.Fatalf("lines of %s sum to %d, balance %d, %v, want %d", seller, sum, balance, err, total[seller])
			}
		}
		for _, kind := range everyKind {
			for _, account := range everyAccount {
				typ, has := store.LineOf(kind, account)
				if touched[kind][account] && account != books.Seller && !has && !slices.Contains(kindsWithoutALine, kind) {
					t.Errorf("%s %s has no line", kind, account)
				}
				if has && (account == books.Seller || typ == paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_UNSPECIFIED ||
					paymentv1.WalletTransactionType_name[int32(typ)] == "") {
					t.Errorf("%s %s has the line %s", kind, account, typ)
				}
			}
		}
	})
}

func TestAPayoutLineFollowsItsPayout(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedSaleOf(t, s, "S", "o-line", 1_000_000)
		request := func(key string) string {
			p, err := s.wallets.RequestPayoutTx(ctx, payoutReq("S", key, 200000))
			if err != nil {
				t.Fatal(err)
			}
			return p.ID
		}
		resolve := func(id string, outcome store.PayoutStatus) {
			if _, err := s.wallets.ResolvePayoutTx(ctx, id, outcome, "reviewed", "fp", false); err != nil {
				t.Fatal(err)
			}
		}
		lines := func(id string) (out []string) {
			entries, _, err := s.ledger.ListEntries(ctx, "S", 0, 100)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.ReferenceID == id {
					out = append(out, fmt.Sprintf("%s %d %s", e.Type, e.Amount, e.Status))
				}
			}
			return out
		}
		want := func(id string, expected ...string) {
			t.Helper()
			if got := fmt.Sprint(lines(id)); got != fmt.Sprint(expected) {
				t.Fatalf("lines = %s, want %v", got, expected)
			}
		}
		refused, paid := request("k-1"), request("k-2")
		want(refused, "PAYOUT -200000 PENDING")
		resolve(refused, store.PayoutStatusRejected)
		want(refused, "PAYOUT 200000 REJECTED", "PAYOUT -200000 REJECTED")
		resolve(paid, store.PayoutStatusCompleted)
		want(paid, "PAYOUT -200000 COMPLETED")
	})
}

func TestALineOfBothStoresNamesItsBatch(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		book(t, s, books.CorrectionBatch(books.KindAdjustment, "a", "S", "o1", -1000), books.PayoutBatch("p", "S", 200))
		entries, _, err := s.ledger.ListEntries(context.Background(), "S", 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range entries {
			got = append(got, fmt.Sprintf("%s %s %d %q", e.BatchID, e.Type, e.BatchAmount, e.OrderID))
		}
		slices.Sort(got)
		want := []string{`adjustment:a ADJUSTMENT -1000 "o1"`, `payout:p PAYOUT -200 ""`}
		if !slices.Equal(got, want) {
			t.Errorf("lines = %v, want %v", got, want)
		}
	})
}

func TestEveryPayoutStatusHasALineStatus(t *testing.T) {
	want := map[paymentv1.PayoutStatus]string{
		paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING:    "PENDING",
		paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING: "PENDING",
		paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED:  "COMPLETED",
		paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED:   "REJECTED",
		paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED:     "FAILED",
	}
	values := paymentv1.PayoutStatus(0).Descriptor().Values()
	for i := range values.Len() {
		status := paymentv1.PayoutStatus(values.Get(i).Number())
		if status == paymentv1.PayoutStatus_PAYOUT_STATUS_UNSPECIFIED {
			continue
		}
		line := store.NewWalletEntry("s", "payout:p", "", "p", paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PAYOUT, -1, -1, status, time.Time{})
		if expected, ok := want[status]; !ok || line.Status != expected {
			t.Errorf("line status of %s = %q, want %q", status, line.Status, expected)
		}
	}
}
