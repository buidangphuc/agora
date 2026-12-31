package settlement_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

func TestAnySeriesOfUndosAndDirectRefundsEndsAtZero(t *testing.T) {
	for seed := range uint64(300) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) { runUndoSeries(t, seed) })
	}
}

func runUndoSeries(t *testing.T, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 7))
	upTo := func(n int64) int64 {
		if n <= 0 {
			return 0
		}
		return rng.Int64N(n + 1)
	}
	r := newUndoRig(t)
	items, shipping := 1+rng.Int64N(500000), upTo(50000)
	platform := upTo(items)
	if rng.IntN(4) == 0 {
		platform = items
		shipping++
	}
	value := items + shipping - platform
	if value == 0 {
		value, shipping = 1, shipping+1
	}
	shipPaid := min(shipping, value)
	goodsPaid := value - shipPaid
	xu := upTo(value)
	tx := r.paidWithXu("o", value-xu, xu)
	credit := paidBreakdownRecord(t, "o", value-xu, goods(items, 0, platform), "s1")

	var steps []func()
	var seen, known, goodsDone, shipDone, returns, directs, goodwills int64
	voucherAt := func(done int64) int64 {
		if goodsPaid == 0 {
			return 0
		}
		return undocalc.Share(platform, done, goodsPaid)
	}
	decide := func(u undo, goodsPart, shipPart int64) {
		before := voucherAt(goodsDone)
		u.before = known
		goodsDone, shipDone, seen = goodsDone+goodsPart, shipDone+shipPart, seen+goodsPart+shipPart
		known += goodsPart + shipPart
		u.order, u.channel, u.value, u.shipping, u.asked = "o", byProvider, goodsPart+shipPart, shipPart, goodsPart+shipPart
		if goodsPaid == 0 {
			u.allGoods = u.kind == undoCancel || (u.kind == undoReturn && shipDone == shipPaid)
		} else if u.kind != undoCancel {
			u.allGoods = goodsDone == goodsPaid
		}
		u.xu = undocalc.Share(xu, seen, value) - undocalc.Share(xu, seen-u.value, value)
		u.goodsPaid, u.goodsUndone, u.voucherUndone = goodsPaid, goodsDone, voucherAt(goodsDone)
		u.voucher = u.voucherUndone - before
		x := u.record(t)
		steps = append(steps, func() { r.handle(x, x) })
	}
	for range rng.IntN(6) {
		left := value - seen
		if left == 0 {
			break
		}
		if rng.IntN(3) == 0 {
			amount := 1 + rng.Int64N(left)
			directs++
			id := fmt.Sprint(directs)
			if rng.IntN(2) == 0 || goodsPaid == 0 {
				part := min(amount, goodsPaid-goodsDone)
				goodsDone, shipDone, seen = goodsDone+part, shipDone+amount-part, seen+amount
				known += amount
			}
			steps = append(steps, func() {
				got := r.status(t, tx.ID)
				if rest := min(amount, got.Value()-got.RefundedValue()); rest > 0 {
					if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, id, rest, "goodwill"); err != nil {
						t.Fatal(err)
					}
				}
			})
			continue
		}
		goodsPart := upTo(goodsPaid - goodsDone)
		var shipPart int64
		if rng.IntN(3) == 0 {
			shipPart = upTo(shipPaid - shipDone)
		}
		goodwill := rng.IntN(3) == 0
		if goodwill && goodsPaid == 0 {
			shipPart = min(shipPart, shipPaid-shipDone-1)
		}
		if goodsPart+shipPart <= 0 {
			continue
		}
		if goodwill {
			goodwills++
			decide(undo{kind: orderv1.UndoKind_UNDO_KIND_GOODWILL, refundID: fmt.Sprintf("g%d", goodwills)}, goodsPart, shipPart)
			continue
		}
		returns++
		decide(undo{kind: undoReturn, returnID: fmt.Sprint(returns)}, goodsPart, shipPart)
	}
	decide(undo{kind: undoCancel, allGoods: true}, goodsPaid-goodsDone, shipPaid-shipDone)

	at := rng.IntN(len(steps) + 1)
	for i := 0; i <= len(steps); i++ {
		if i == at {
			r.handle(credit, credit)
		}
		if i < len(steps) {
			steps[i]()
		}
	}
	for typ, entries := range r.entries(t, "s1") {
		for _, e := range entries {
			positive := typ == store.LedgerTypeOrderSettlement || typ == store.LedgerTypeCommissionReversal
			if (e.Amount > 0) != positive {
				t.Fatalf("seed %d: %s of %d for %s", seed, typ, e.Amount, e.ReferenceID)
			}
		}
	}
	if got := r.status(t, tx.ID); got.Status != store.PaymentStatusRefunded {
		t.Fatalf("seed %d: payment %+v, want REFUNDED", seed, got)
	}
	r.wantBalance(0)
}
