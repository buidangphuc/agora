package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// creditOf books a referenced settlement credit for seller through the old writer and returns
// the payment it belongs to, so refunds can follow it.
func creditOf(t *testing.T, s stores, seller, order string, amount int64) store.PaymentTransaction {
	t.Helper()
	tx := paidTx(t, s, order, amount)
	if _, created, err := s.ledger.AppendEntryOnce(context.Background(), store.LedgerEntry{
		SellerID: seller, Type: store.LedgerTypeOrderSettlement, Amount: amount,
		Status: store.LedgerStatusCompleted, ReferenceID: tx.ID,
	}); err != nil || !created {
		t.Fatalf("credit: %v %v", created, err)
	}
	return tx
}

func releasedCredit(t *testing.T, s stores, seller, order string, amount int64) store.PaymentTransaction {
	t.Helper()
	tx := creditOf(t, s, seller, order, amount)
	release(t, s, seller, order)
	return tx
}

func saleOf(t *testing.T, s stores, seller, order string, amount int64) {
	t.Helper()
	book(t, s, storetest.Sale(order, seller, amount))
}

func releasedSaleOf(t *testing.T, s stores, seller, order string, amount int64) {
	t.Helper()
	saleOf(t, s, seller, order, amount)
	release(t, s, seller, order)
}

func book(t *testing.T, s stores, batches ...books.Batch) {
	t.Helper()
	for _, b := range batches {
		if err := s.book(b); err != nil {
			t.Fatalf("book %s: %v", b.ID, err)
		}
	}
}

func release(t *testing.T, s stores, seller, order string) {
	t.Helper()
	if err := s.settle.ReleaseOrder(context.Background(), order, seller, time.Now()); err != nil {
		t.Fatalf("release %s: %v", order, err)
	}
}

var payoutSeq atomic.Int64

func payout(s stores, seller string, amount int64) error {
	_, err := s.wallets.RequestPayoutTx(context.Background(),
		payoutReq(seller, fmt.Sprintf("hold-%d", payoutSeq.Add(1)), amount))
	return err
}

func fundsOf(t *testing.T, s stores, seller string) store.Withdrawal {
	t.Helper()
	funds, err := s.ledger.SellerFunds(context.Background(), []string{seller})
	if err != nil {
		t.Fatal(err)
	}
	return funds[seller]
}

func wantFunds(t *testing.T, s stores, seller string, balance, held, withdrawable int64) {
	t.Helper()
	got := fundsOf(t, s, seller)
	if got.Balance != balance || got.Held != held || got.Withdrawable != withdrawable {
		t.Fatalf("funds of %s = %+v, want balance %d held %d withdrawable %d", seller, got, balance, held, withdrawable)
	}
	if b, err := s.ledger.Balance(context.Background(), seller); err != nil || b != balance {
		t.Fatalf("Balance = %d, %v, want %d", b, err, balance)
	}
}

func payoutLines(t *testing.T, s stores, seller string) int {
	t.Helper()
	got, _ := ledgerOf(t, s, seller)
	return len(got[store.LedgerTypePayout])
}

// goodsUndo is an undo of goods of amount, paid online, without commission.
func goodsUndo(id, order, seller string, amount int64) books.Undo {
	return books.Undo{
		ID: id, OrderID: order, SellerID: seller, Kind: orderv1.UndoKind_UNDO_KIND_GOODWILL,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, Goods: amount, Money: amount, GoodsPaid: amount, GoodsUndone: amount,
	}
}

func batchOf(t *testing.T) func(books.Batch, bool) books.Batch {
	return func(b books.Batch, ok bool) books.Batch {
		t.Helper()
		if !ok {
			t.Fatal("nothing to write")
		}
		return b
	}
}

func TestProceedsAreHeldUntilTheReturnsAreClosed(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		for _, order := range []string{"o-paid", "o-shipped", "o-completed"} {
			saleOf(t, s, "s", order, 100000)
		}
		if err := payout(s, "s", 1); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("want ErrFundsOnHold, got %v", err)
		}
		if n := payoutLines(t, s, "s"); n != 0 {
			t.Fatalf("payout lines = %d, want 0", n)
		}
		wantFunds(t, s, "s", 300000, 300000, 0)
	})
}

func TestOnlyTheClosedOrderIsPayable(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		saleOf(t, s, "s", "o1", 300000)
		saleOf(t, s, "s", "o2", 500000)
		release(t, s, "s", "o1")
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("first payout: %v", err)
		}
		if err := payout(s, "s", 1); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("second payout: want ErrFundsOnHold, got %v", err)
		}
	})
}

func TestAHeldSaleIsHeldNetOfItsDeductions(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "s", "o-old", 300000)
		sale := batchOf(t)(books.Sale{OrderID: "o-new", SellerID: "s", Money: 500000, Commission: 20000, RateBps: 400}.Batch())
		book(t, s, sale,
			batchOf(t)(goodsUndo("rpc:r1", "o-new", "s", 100000).Batch(0)),
			batchOf(t)(goodsUndo("rpc:r2", "o-new", "s", 50000).Batch(0)))
		wantFunds(t, s, "s", 630000, 330000, 300000)
	})
}

func TestAnyKindOfEntryOfAnOpenOrderIsHeld(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		of := batchOf(t)
		cashUndo := func(id, order string) books.Undo {
			return books.Undo{ID: id, OrderID: order, SellerID: "s", Channel: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, Xu: 100, Voucher: 200, Money: 700}
		}
		sale := func(order string) books.Batch { return storetest.Sale(order, "s", 10000) }
		written := map[books.Kind][]books.Batch{
			books.KindSale:             {sale("o-sale")},
			books.KindCodSale:          {of(books.Sale{OrderID: "o-cod", SellerID: "s", Xu: 500, Voucher: 500, Cash: true}.Batch())},
			books.KindUndo:             {sale("o-undo"), of(goodsUndo("rpc:u", "o-undo", "s", 3000).Batch(0))},
			books.KindCodUndo:          {sale("o-codundo"), of(cashUndo("rpc:c", "o-codundo").Batch(0))},
			books.KindCompensation:     {of(cashUndo("rpc:k", "o-comp").Compensation(400))},
			books.KindCompensationCash: {of(cashUndo("rpc:kc", "o-compcash").CompensationCash())},
			books.KindCompensationBack: {sale("o-back"), of(cashUndo("rpc:kb", "o-back").CompensationBack(600))},
		}
		var total int64
		for kind, batches := range written {
			if last := batches[len(batches)-1]; last.Kind != kind {
				t.Fatalf("fixture of %s ends with %s", kind, last.Kind)
			}
			for _, b := range batches {
				book(t, s, b)
				for _, l := range b.Lines {
					if l.Account == books.Seller {
						total += l.Amount
					}
				}
			}
		}
		wantFunds(t, s, "s", total, total, 0)
		for _, batches := range written {
			release(t, s, "s", batches[0].OrderID)
		}
		wantFunds(t, s, "s", total, 0, total)
	})
}

func TestTheDebtOfOneOrderFreesNothing(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		saleOf(t, s, "s", "o-held", 500000)
		book(t, s, batchOf(t)(goodsUndo("rpc:d", "o-debt", "s", 5000).Batch(0)))
		wantFunds(t, s, "s", 495000, 500000, 0)
		if err := payout(s, "s", 1); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("want ErrFundsOnHold, got %v", err)
		}
	})
}

func TestFundsOfAManyOrderSellerAreFast(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id)
		SELECT 'sale:o' || n, $1, 's', 'o' || n, 'o' || n FROM generate_series(1, 20000) n`, string(books.KindSale))
	mustExec(t, pool, `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount)
		SELECT 'sale:o' || n, a.account, a.owner, 'o' || n, a.amount FROM generate_series(1, 20000) n,
		(VALUES ($1, 's', 100), ($2, '', -100)) AS a (account, owner, amount)`, string(books.Seller), string(books.BuyerMoney))
	mustExec(t, pool, `ANALYZE ledger_batches, ledger_entries`)
	repo := store.NewPostgresLedgerRepository(pool)
	const runs = 100
	took := make([]time.Duration, runs)
	for i := range took {
		start := time.Now()
		got, err := repo.SellerFunds(context.Background(), []string{"s"})
		took[i] = time.Since(start)
		if err != nil || got["s"].Balance != 2000000 || got["s"].Held != 2000000 {
			t.Fatalf("funds = %+v, %v", got, err)
		}
	}
	slices.Sort(took)
	if p95 := took[runs*95/100-1]; p95 > 50*time.Millisecond {
		t.Errorf("p95 = %s, want below 50ms", p95)
	}
}

func TestHold_ConcurrentPayoutsCannotOverdraw(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "s", "o-old", 100000)
		saleOf(t, s, "s", "o-new", 500000)
		var ok, held atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				switch err := payout(s, "s", 40000); {
				case err == nil:
					ok.Add(1)
				case errors.Is(err, store.ErrFundsOnHold):
					held.Add(1)
				default:
					t.Errorf("unexpected: %v", err)
				}
			}()
		}
		close(start)
		wg.Wait()
		if _, bal := ledgerOf(t, s, "s"); ok.Load() != 2 || held.Load() != 6 || bal != 520000 {
			t.Fatalf("ok=%d held=%d balance=%d, want 2/6/520000", ok.Load(), held.Load(), bal)
		}
	})
}

func TestHold_RefundOfHeldSaleLeavesOlderProceedsWithdrawable(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "s", "o-old", 300000)
		saleOf(t, s, "s", "o-new", 500000)
		book(t, s, batchOf(t)(goodsUndo("rpc:r1", "o-new", "s", 500000).Batch(0)))
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("payout of the older proceeds: %v", err)
		}
	})
}

func TestHold_RefundPastWindowReducesWithdrawable(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "s", "o-old", 500000)
		book(t, s, batchOf(t)(goodsUndo("rpc:r1", "o-old", "s", 200000).Batch(0)))
		if err := payout(s, "s", 300001); !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("want ErrInsufficientBalance, got %v", err)
		}
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("payout 300000: %v", err)
		}
	})
}

func TestHold_AboveBalanceIsInsufficient(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		saleOf(t, s, "s", "o1", 500000)
		if err := payout(s, "s", 500001); !errors.Is(err, store.ErrInsufficientBalance) || errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("want ErrInsufficientBalance, got %v", err)
		}
	})
}

func TestHeldCredits_PlatformVoucherClawbackReducesHeldAmount(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "seller", "o-old", 300000)
		sale := batchOf(t)(books.Sale{OrderID: "o-new", SellerID: "seller", Money: 320000, Voucher: 10000}.Batch())
		u := goodsUndo("rpc:r1", "o-new", "seller", 320000)
		u.Voucher, u.VoucherGoods = 10000, 10000
		book(t, s, sale, batchOf(t)(u.Batch(0)))
		if err := payout(s, "seller", 300000); err != nil {
			t.Fatalf("first payout: %v", err)
		}
		if err := payout(s, "seller", 1); !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("second payout: want ErrInsufficientBalance, got %v", err)
		}
		if _, bal := ledgerOf(t, s, "seller"); bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
	})
}
