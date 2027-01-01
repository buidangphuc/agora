package store_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type walletStores struct {
	stores
	wallets store.WalletRepository
}

type agedSale struct {
	sale
	released bool
}

type cashDebt struct {
	id     string
	amount int64
	closed bool
}

type walletRun struct {
	walletStores
	ctx     context.Context
	seller  string
	balance int64
	entries map[string]int64
	sales   []*agedSale
	payouts []*store.PayoutRequest
	fees    []store.LedgerEntry
	seq     int
	debts   []*cashDebt
}

func (r *walletRun) id(kind string) string {
	r.seq++
	return fmt.Sprintf("%s-%s%d", r.seller, kind, r.seq)
}

func (r *walletRun) ruled() int64 {
	var sum int64
	for _, d := range r.debts {
		if !d.closed {
			sum += d.amount
		}
	}
	return sum
}

func (r *walletRun) openDebt(t *rapid.T) {
	d := &cashDebt{id: r.id("d"), amount: rapid.Int64Range(1, 1_000_000).Draw(t, "debt")}
	for range 2 {
		if _, err := r.settle.BookUndo(r.ctx, ruledCash(d.id, r.seller, d.amount)); err != nil {
			t.Fatalf("open debt %s: %v", d.id, err)
		}
	}
	r.debts = append(r.debts, d)
}

func (r *walletRun) endDebt(t *rapid.T) {
	if len(r.debts) == 0 {
		return
	}
	d := rapid.SampledFrom(r.debts).Draw(t, "ended debt")
	if err := r.settle.MoveUndoCash(r.ctx, "return:"+d.id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE); err != nil {
		t.Fatalf("end debt %s: %v", d.id, err)
	}
	d.closed = true
}

func (r *walletRun) held() int64 {
	sum := r.ruled()
	for _, x := range r.sales {
		if !x.released && x.net() > 0 {
			sum += x.net()
		}
	}
	return sum
}

func (r *walletRun) free() int64 { return max(0, r.balance-r.held()) }

func (r *walletRun) refusal(amount int64) error {
	switch {
	case amount > r.balance:
		return store.ErrInsufficientBalance
	case amount > r.free():
		return store.ErrFundsOnHold
	}
	return nil
}

func (r *walletRun) book(typ, ref string, amount int64) {
	if amount != 0 {
		r.entries[typ+" "+ref] = amount
		r.balance += amount
	}
}

func (r *walletRun) amount(t *rapid.T) int64 {
	free, balance := r.free(), max(0, r.balance)
	return max(1, rapid.OneOf(
		rapid.Int64Range(1, max(1, free)), rapid.Int64Range(free, free+1), rapid.Int64Range(balance, balance+1),
	).Draw(t, "amount"))
}

func (r *walletRun) release(t *rapid.T) {
	if len(r.sales) == 0 {
		return
	}
	x := rapid.SampledFrom(r.sales).Draw(t, "released sale")
	if err := r.settle.ReleaseOrder(r.ctx, x.order, r.seller, time.Now()); err != nil {
		t.Fatalf("release %s: %v", x.order, err)
	}
	x.released = true
}

func (r *walletRun) credit(t *rapid.T) {
	x := &agedSale{}
	x.seller, x.order, x.payment = r.seller, r.id("o"), r.id("p")
	x.paid = rapid.Int64Range(1, 1_000_000).Draw(t, "paid")
	x.share = rapid.Int64Range(0, x.paid).Draw(t, "share")
	x.commission = rapid.Int64Range(0, x.paid).Draw(t, "commission")
	paySale(r.ctx, t, r.stores, &x.sale)
	batch, _ := books.Sale{OrderID: x.order, SellerID: r.seller, Money: x.paid, Voucher: x.share, Commission: x.commission}.Batch()
	if err := r.stores.book(batch); err != nil {
		t.Fatal(err)
	}
	r.book(store.LedgerTypeOrderSettlement, x.order, x.paid+x.share)
	r.book(store.LedgerTypeCommission, x.order, -x.commission)
	r.sales = append(r.sales, x)
}

func (r *walletRun) refund(t *rapid.T) {
	open := slices.DeleteFunc(slices.Clone(r.sales), func(x *agedSale) bool { return x.refunded == x.paid })
	if len(open) == 0 {
		return
	}
	x := rapid.SampledFrom(open).Draw(t, "sale")
	left := x.paid - x.refunded
	amount := rapid.OneOf(rapid.Just(left), rapid.Int64Range(1, left)).Draw(t, "refunded")
	tx, err := r.payments.GetTransaction(r.ctx, x.payment)
	if err != nil {
		t.Fatal(err)
	}
	in := storetest.Undo(tx, r.id("r"), amount, r.seller, x.share)
	key := in.Undo.ID
	for range 2 {
		got, err := r.settle.BookUndo(r.ctx, in)
		if err != nil || got.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
			t.Fatalf("refund %s: %+v %v", key, got, err)
		}
	}
	d0, r0, c0 := x.entries(x.refunded)
	x.refunded += amount
	d1, r1, c1 := x.entries(x.refunded)
	r.book(store.LedgerTypeRefundDeduction, key, d1-d0)
	r.book(store.LedgerTypeCommissionReversal, key, r1-r0)
	r.book(store.LedgerTypePlatformVoucherClawback, key, c1-c0)
}

func (r *walletRun) requestPayout(t *rapid.T) {
	p := payoutReq(r.seller, r.id("k"), r.amount(t))
	p.ID = r.id("payout")
	want := r.refusal(p.Amount)
	got, err := r.wallets.RequestPayoutTx(r.ctx, p)
	if !errors.Is(err, want) {
		t.Fatalf("payout of %d with balance %d, held %d: %v, want %v", p.Amount, r.balance, r.held(), err, want)
	}
	if want != nil {
		return
	}
	r.payouts = append(r.payouts, &got)
	r.book(store.LedgerTypePayout, got.ID, -p.Amount)
}

func (r *walletRun) pickPayout(t *rapid.T) *store.PayoutRequest {
	if len(r.payouts) == 0 {
		return nil
	}
	return rapid.SampledFrom(r.payouts).Draw(t, "payout")
}

func (r *walletRun) repeatPayout(t *rapid.T) {
	p := r.pickPayout(t)
	if p == nil {
		return
	}
	again := payoutReq(r.seller, p.IdempotencyKey, p.Amount)
	if got, err := r.wallets.RequestPayoutTx(r.ctx, again); err != nil || got.ID != p.ID {
		t.Fatalf("repeated key returned payout %s, %v, want %s", got.ID, err, p.ID)
	}
	again.Amount++
	if _, err := r.wallets.RequestPayoutTx(r.ctx, again); !errors.Is(err, store.ErrPayoutKeyConflict) {
		t.Fatalf("repeated key with another amount: %v, want a conflict", err)
	}
}

func (r *walletRun) feesAfter(p *store.PayoutRequest) int64 {
	var sum int64
	for _, fee := range r.fees {
		if fee.CreatedAt.After(p.CreatedAt) {
			sum -= fee.Amount
		}
	}
	return sum
}

func (r *walletRun) resolvePayout(t *rapid.T) {
	p := r.pickPayout(t)
	if p == nil {
		return
	}
	outcome := rapid.SampledFrom([]store.PayoutStatus{store.PayoutStatusCompleted, store.PayoutStatusRejected}).Draw(t, "outcome")
	var want error
	switch {
	case p.Status == outcome:
	case p.Status != store.PayoutStatusPending:
		want = store.ErrPayoutNotResolvable
	case outcome == store.PayoutStatusCompleted && r.balance+r.feesAfter(p) < r.held():
		want = store.ErrSellerBalanceShort
	}
	got, err := r.wallets.ResolvePayoutTx(r.ctx, p.ID, outcome, "reviewed", "resolver-fp", false)
	if !errors.Is(err, want) {
		t.Fatalf("resolve %d payout as %d with balance %d, held %d: %v, want %v", p.Status, outcome, r.balance, r.held(), err, want)
	}
	if want != nil {
		return
	}
	if got.AlreadyResolved != (p.Status == outcome) {
		t.Fatalf("resolve %d payout as %d reports already resolved = %v", p.Status, outcome, got.AlreadyResolved)
	}
	if p.Status == store.PayoutStatusPending && outcome == store.PayoutStatusRejected {
		r.book(store.LedgerTypePayout, p.ID+":back", p.Amount)
	}
	p.Status = outcome
}

func (r *walletRun) chargeFee(t *rapid.T) {
	fee := store.LedgerEntry{SellerID: r.seller, Type: store.LedgerTypeSubscriptionFee, Amount: -r.amount(t), ReferenceID: r.id("fee")}
	var want error
	if -fee.Amount > r.balance {
		want = store.ErrInsufficientBalance
	}
	got := fee
	got.CreatedAt = time.Now()
	id, created, err := r.ledger.ChargeFee(r.ctx, fee.SellerID, -fee.Amount, fee.ReferenceID)
	got.ID = id
	if !errors.Is(err, want) || created != (want == nil) {
		t.Fatalf("fee of %d with balance %d, held %d: created=%v %v, want %v", -fee.Amount, r.balance, r.held(), created, err, want)
	}
	if want != nil {
		return
	}
	r.fees = append(r.fees, got)
	r.book(fee.Type, fee.ReferenceID, fee.Amount)
}

func (r *walletRun) repeatFee(t *rapid.T) {
	if len(r.fees) == 0 {
		return
	}
	fee := rapid.SampledFrom(r.fees).Draw(t, "fee")
	if id, created, err := r.ledger.ChargeFee(r.ctx, fee.SellerID, -fee.Amount, fee.ReferenceID); err != nil || created || id != fee.ID {
		t.Fatalf("repeated fee: entry %s created=%v %v, want %s", id, created, err, fee.ID)
	}
	if _, _, err := r.ledger.ChargeFee(r.ctx, fee.SellerID, 1-fee.Amount, fee.ReferenceID); !errors.Is(err, store.ErrFeeReferenceConflict) {
		t.Fatalf("repeated fee with another amount: %v, want a conflict", err)
	}
}

func (r *walletRun) check(t *rapid.T) {
	if got := bookedFor(r.ctx, t, r.stores, r.seller); !maps.Equal(got, r.entries) {
		t.Fatalf("ledger\n got %v\nwant %v", got, r.entries)
	}
	funds, err := r.ledger.SellerFunds(r.ctx, []string{r.seller})
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.Withdrawal{Balance: r.balance, Held: r.held(), Withdrawable: r.free(), HeldForRulings: r.ruled()}); funds[r.seller] != want {
		t.Fatalf("funds %+v, want %+v", funds[r.seller], want)
	}
	for _, p := range r.payouts {
		got, err := r.wallets.GetPayoutRequest(r.ctx, p.ID)
		if err != nil || got.Status != p.Status || got.Amount != p.Amount {
			t.Fatalf("payout %+v, %v, want status %d and amount %d", got, err, p.Status, p.Amount)
		}
	}
}

func checkWallet(t *testing.T, open func() walletStores) {
	runs := 0
	rapid.Check(t, func(t *rapid.T) {
		runs++
		r := &walletRun{
			walletStores: open(), ctx: context.Background(), seller: fmt.Sprintf("w%d", runs),
			entries: map[string]int64{},
		}
		t.Repeat(map[string]func(*rapid.T){
			"release": r.release, "credit": r.credit, "refund": r.refund,
			"payout": r.requestPayout, "repeat payout": r.repeatPayout, "resolve": r.resolvePayout,
			"fee": r.chargeFee, "repeat fee": r.repeatFee, "debt": r.openDebt, "end of debt": r.endDebt, "": r.check,
		})
	})
}

func TestNoDebitExceedsTheWithdrawableMoney_Property(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		limitRapid(t, 500, 40)
		checkWallet(t, func() walletStores {
			p, l := fake.NewInMemoryPaymentRepository(), fake.NewInMemoryLedgerRepository()
			return walletStores{
				stores: stores{
					settle: fake.NewInMemorySettlementLedger(p, l), ledger: l, payments: p,
					book: func(b books.Batch) error { _, err := l.Book(b); return err },
					receive: func(tx store.PaymentTransaction) error {
						p.LinkReceipt(tx.ID, "mock", "txn-"+tx.ID, tx.Amount)
						return nil
					},
				},
				wallets: fake.NewInMemoryWalletRepository(l),
			}
		})
	})
	t.Run("postgres", func(t *testing.T) {
		limitRapid(t, 100, 25)
		s, pool := commissionPostgres(t)
		w := walletStores{stores: s, wallets: store.NewPostgresWalletRepository(pool)}
		checkWallet(t, func() walletStores { return w })
	})
}
