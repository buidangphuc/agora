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

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

type walletStores struct {
	stores
	wallets store.WalletRepository
}

type agedSale struct {
	sale
	released bool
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
}

func (r *walletRun) id(kind string) string {
	r.seq++
	return fmt.Sprintf("%s-%s%d", r.seller, kind, r.seq)
}

func (r *walletRun) held() int64 {
	var sum int64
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
	for typ, amount := range map[string]int64{store.LedgerTypeOrderSettlement: x.paid + x.share, store.LedgerTypeCommission: -x.commission} {
		if amount == 0 {
			continue
		}
		if _, _, err := r.ledger.AppendEntryOnce(r.ctx, store.LedgerEntry{
			SellerID: r.seller, Type: typ, Amount: amount, ReferenceID: x.payment,
		}); err != nil {
			t.Fatal(err)
		}
		r.book(typ, x.payment, amount)
	}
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
	key := r.id("r")
	req := store.RefundRequest{
		PaymentID: x.payment, Key: key, Source: store.RefundSourceSellerOrAdmin, SourceID: key, Requested: amount, Mode: store.RefundClamp,
		Value: amount, Undo: storetest.Sums(x.paid, x.refunded+amount, x.share),
	}
	for range 2 {
		if _, err := r.settle.ApplyRefund(r.ctx, req); err != nil {
			t.Fatalf("refund %s: %v", key, err)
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
	r.book(store.LedgerTypePayout, store.PayoutDebitReference(r.seller, p.IdempotencyKey), -p.Amount)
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
		r.book(store.LedgerTypePayout, store.PayoutReversalReference(p.ID), p.Amount)
	}
	p.Status = outcome
}

func (r *walletRun) chargeFee(t *rapid.T) {
	fee := store.LedgerEntry{SellerID: r.seller, Type: store.LedgerTypeSubscriptionFee, Amount: -r.amount(t), ReferenceID: r.id("fee")}
	var want error
	if -fee.Amount > r.balance {
		want = store.ErrInsufficientBalance
	}
	got, created, err := r.ledger.AppendDebitOnce(r.ctx, fee)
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
	again := store.LedgerEntry{SellerID: fee.SellerID, Type: fee.Type, Amount: fee.Amount, ReferenceID: fee.ReferenceID}
	if got, created, err := r.ledger.AppendDebitOnce(r.ctx, again); err != nil || created || got.ID != fee.ID {
		t.Fatalf("repeated fee: entry %s created=%v %v, want %s", got.ID, created, err, fee.ID)
	}
	again.Amount--
	if _, _, err := r.ledger.AppendDebitOnce(r.ctx, again); !errors.Is(err, store.ErrFeeReferenceConflict) {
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
	if want := (store.Withdrawal{Balance: r.balance, Held: r.held(), Withdrawable: r.free()}); funds[r.seller] != want {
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
			"fee": r.chargeFee, "repeat fee": r.repeatFee, "": r.check,
		})
	})
}

func TestNoDebitExceedsTheWithdrawableMoney_Property(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		limitRapid(t, 500, 40)
		checkWallet(t, func() walletStores {
			p, l := fake.NewInMemoryPaymentRepository(), fake.NewInMemoryLedgerRepository()
			return walletStores{
				stores:  stores{settle: fake.NewInMemorySettlementLedger(p, l), ledger: l, payments: p},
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
