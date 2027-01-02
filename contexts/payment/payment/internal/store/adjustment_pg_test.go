package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type correctionRig struct {
	store.CorrectionStore
	pool    *pgxpool.Pool
	seed    func(t *testing.T, batches ...books.Batch)
	lines   func(t *testing.T, batchID string) []books.Line
	item    func(t *testing.T, it fake.Item)
	codSale func(t *testing.T, orderID, sellerID string)
	undo    func(t *testing.T, orderID, undoID, sellerID string, booked bool)
	release func(t *testing.T, orderID, sellerID string, amount int64)
	payout  func(t *testing.T, sellerID string, amount int64) string
	erase   func(t *testing.T, userID string)
	balance func(t *testing.T, sellerID string) int64
	debts   func(t *testing.T, sellerID string) []store.SellerDebt
	told    func() []store.BalanceChange

	releaseOrder func(t *testing.T, orderID, sellerID string)
	payoutStatus func(t *testing.T, id string, status store.PayoutStatus)
	payoutAmount func(t *testing.T, id string, amount int64)
	payoutBack   func(t *testing.T, id string)
}

func memoryCorrections(*testing.T) correctionRig {
	ledger := fake.NewInMemoryLedgerRepository()
	settlement := fake.NewInMemorySettlementLedger(fake.NewInMemoryPaymentRepository(), ledger)
	wallet := fake.NewInMemoryWalletRepository(ledger)
	corrections := fake.NewInMemoryCorrections(settlement, wallet)
	return correctionRig{
		releaseOrder: func(t *testing.T, orderID, sellerID string) {
			t.Helper()
			if err := settlement.ReleaseOrder(t.Context(), orderID, sellerID, time.Now()); err != nil {
				t.Fatal(err)
			}
		},
		payoutStatus: func(_ *testing.T, id string, status store.PayoutStatus) { corrections.PutPayoutStatus(id, status) },
		payoutAmount: func(_ *testing.T, id string, amount int64) { corrections.PutPayoutAmount(id, amount) },
		payoutBack:   func(t *testing.T, id string) { t.Helper(); payoutNotSent(t, wallet, id) },
		item:         func(_ *testing.T, it fake.Item) { corrections.PutItem(it) },
		codSale:      func(_ *testing.T, orderID, sellerID string) { corrections.PutCashSale(orderID, sellerID) },
		undo: func(_ *testing.T, orderID, undoID, sellerID string, booked bool) {
			corrections.PutUndo(orderID, undoID, sellerID, booked)
		},
		release: func(t *testing.T, orderID, sellerID string, amount int64) {
			t.Helper()
			if _, err := ledger.Book(storetest.Sale(orderID, sellerID, amount)); err != nil {
				t.Fatal(err)
			}
			ledger.Release(orderID, sellerID, time.Now())
		},
		payout: func(t *testing.T, sellerID string, amount int64) string {
			t.Helper()
			return askPayout(t, wallet, sellerID, amount)
		},
		erase: func(_ *testing.T, userID string) { ledger.Erase(userID) },
		debts: func(_ *testing.T, sellerID string) []store.SellerDebt { return ledger.Debts(sellerID) },
		told:  func() []store.BalanceChange { _, balances, _ := ledger.Changes(); return balances },
		balance: func(t *testing.T, sellerID string) int64 {
			t.Helper()
			balance, err := ledger.Balance(context.Background(), sellerID)
			if err != nil {
				t.Fatal(err)
			}
			return balance
		},
		CorrectionStore: corrections,
		seed: func(t *testing.T, batches ...books.Batch) {
			t.Helper()
			for _, b := range batches {
				if _, err := ledger.Book(b); err != nil {
					t.Fatalf("book %s: %v", b.ID, err)
				}
			}
		},
		lines: func(_ *testing.T, batchID string) []books.Line { return corrections.Lines(batchID) },
	}
}

func postgresCorrections(t *testing.T) correctionRig {
	pool := migratedPool(t)
	told := &toldChanges{}
	return correctionRig{
		CorrectionStore: store.NewPostgresCorrections(pool, told.money(t, pool)),
		pool:            pool,
		releaseOrder: func(t *testing.T, orderID, sellerID string) {
			t.Helper()
			ledger := store.NewPostgresSettlementLedger(pool, newOutbox(t, pool), nil, told.money(t, pool))
			if err := ledger.ReleaseOrder(t.Context(), orderID, sellerID, time.Now()); err != nil {
				t.Fatal(err)
			}
		},
		payoutStatus: func(t *testing.T, id string, status store.PayoutStatus) {
			t.Helper()
			mustExec(t, pool, `UPDATE payout_requests SET status = $1, transfer_code = $3, approved_at = now() WHERE id = $2`,
				int32(status), id, nextTransferCode())
		},
		payoutAmount: func(t *testing.T, id string, amount int64) {
			t.Helper()
			mustExec(t, pool, `UPDATE payout_requests SET amount = $1 WHERE id = $2`, amount, id)
		},
		payoutBack: func(t *testing.T, id string) {
			t.Helper()
			payoutNotSent(t, store.NewPostgresWalletRepository(pool, storetest.Money(pool)), id)
		},
		item: func(t *testing.T, it fake.Item) {
			t.Helper()
			var resolved *time.Time
			if it.Resolved {
				resolved = &it.LastSeen
			}
			mustExec(t, pool, `INSERT INTO reconciliation_items (rule, subject_id, ours, theirs, first_seen, last_seen, resolved_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (rule, subject_id) DO UPDATE SET ours = EXCLUDED.ours,
				theirs = EXCLUDED.theirs, first_seen = EXCLUDED.first_seen, last_seen = EXCLUDED.last_seen,
				resolved_at = EXCLUDED.resolved_at`, it.Rule, it.ID, it.Ours, it.Theirs, it.FirstSeen, it.LastSeen, resolved)
			if a := it.Amount; a != nil {
				mustExec(t, pool, `INSERT INTO reconciliation_amounts (rule, subject_id, ours, theirs, seller_id, order_id, amount, compared_at)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (rule, subject_id) DO UPDATE SET ours = EXCLUDED.ours,
					theirs = EXCLUDED.theirs, seller_id = EXCLUDED.seller_id, order_id = EXCLUDED.order_id, amount = EXCLUDED.amount,
					compared_at = EXCLUDED.compared_at`, it.Rule, it.ID, a.Ours, a.Theirs, a.SellerID, a.OrderID, a.Amount, a.ComparedAt)
			}
		},
		codSale: func(t *testing.T, orderID, sellerID string) {
			t.Helper()
			mustExec(t, pool, `INSERT INTO cod_sales (order_id, seller_id, cash_amount, xu_amount, voucher_amount)
				VALUES ($1, $2, 0, 0, 0)`, orderID, sellerID)
		},
		undo: func(t *testing.T, orderID, undoID, sellerID string, booked bool) {
			t.Helper()
			state, code := "booked", ""
			if !booked {
				state, code = "refused", "invalid_undo"
			}
			mustExec(t, pool, `INSERT INTO payment_undos (undo_id, order_id, seller_id, seq, kind, channel, borne_by, before_value,
				asked_value, goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value, goods_paid,
				goods_undone, all_goods_undone, state, code, decided_at)
				VALUES ($1, $2, $3, 1, 'return', 'seller_cash', 'seller', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false, $4, $5, now())`,
				undoID, orderID, sellerID, state, code)
		},
		release: func(t *testing.T, orderID, sellerID string, amount int64) {
			t.Helper()
			if err := storetest.Released(t.Context(), pool, orderID, sellerID, amount); err != nil {
				t.Fatal(err)
			}
		},
		payout: func(t *testing.T, sellerID string, amount int64) string {
			t.Helper()
			return askPayout(t, store.NewPostgresWalletRepository(pool, storetest.Money(pool)), sellerID, amount)
		},
		erase: func(t *testing.T, userID string) {
			t.Helper()
			mustExec(t, pool, `INSERT INTO erased_accounts (user_id) VALUES ($1)`, userID)
		},
		balance: func(t *testing.T, sellerID string) int64 {
			t.Helper()
			balance, err := store.NewPostgresLedgerRepository(pool).Balance(t.Context(), sellerID)
			if err != nil {
				t.Fatal(err)
			}
			return balance
		},
		debts: func(t *testing.T, sellerID string) []store.SellerDebt { return debtRows(t, pool, sellerID) },
		told: func() []store.BalanceChange {
			told.mu.Lock()
			defer told.mu.Unlock()
			return slices.Clone(told.balances)
		},
		seed: func(t *testing.T, batches ...books.Batch) {
			t.Helper()
			if err := storetest.Write(t.Context(), pool, batches...); err != nil {
				t.Fatal(err)
			}
		},
		lines: func(t *testing.T, batchID string) []books.Line {
			t.Helper()
			rows, err := pool.Query(context.Background(), `SELECT account, amount FROM ledger_entries WHERE batch_id = $1 ORDER BY account DESC`, batchID)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []books.Line
			for rows.Next() {
				var l books.Line
				if err := rows.Scan(&l.Account, &l.Amount); err != nil {
					t.Fatal(err)
				}
				out = append(out, l)
			}
			return out
		},
	}
}

var bothCorrections = map[string]func(*testing.T) correctionRig{"memory": memoryCorrections, "postgres": postgresCorrections}

func ofBatch(key, sellerID, batchID string, amount, balance int64) store.AdjustmentAsked {
	return store.AdjustmentAsked{
		Key: key, SellerID: sellerID, Amount: amount, Reason: wrongBooking, CorrectsBatchID: batchID,
		ExpectedBalance: balance, RequestedBy: "fp",
	}
}

func TestACorrectionIsOneBalancedBatch(t *testing.T) {
	for name, open := range bothCorrections {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.seed(t, storetest.Sale("o1", "S", 5000))

			got, err := r.CreateAdjustment(t.Context(), ofBatch("k1", "S", "sale:o1", -2000, 5000))
			if err != nil {
				t.Fatal(err)
			}
			if got.OrderID != "o1" || got.Amount != -2000 || got.AlreadyBooked || got.CreatedAt.IsZero() {
				t.Errorf("adjustment = %+v", got)
			}
			lines := r.lines(t, "adjustment:"+got.ID)
			slices.SortFunc(lines, func(a, b books.Line) int { return int(a.Amount - b.Amount) })
			want := []books.Line{{Account: books.Seller, Amount: -2000}, {Account: books.Adjustment, Amount: 2000}}
			if !slices.Equal(lines, want) {
				t.Errorf("lines = %+v", lines)
			}
		})
	}
}

func TestACorrectionIsBookedOnce(t *testing.T) {
	for name, open := range bothCorrections {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.seed(t, storetest.Sale("o1", "S", 5000))
			asked := ofBatch("k1", "S", "sale:o1", -2000, 5000)
			first, err := r.CreateAdjustment(t.Context(), asked)
			if err != nil {
				t.Fatal(err)
			}

			again, err := r.CreateAdjustment(t.Context(), asked)
			if err != nil || !again.AlreadyBooked || again.ID != first.ID {
				t.Errorf("repeat = %+v, %v", again, err)
			}
			other := asked
			other.Amount = -1
			if _, err := r.CreateAdjustment(t.Context(), other); !errors.Is(err, store.ErrAdjustmentKeyTaken) {
				t.Errorf("other content: %v", err)
			}
			if _, err := r.CreateAdjustment(t.Context(), ofBatch("k2", "S", "sale:o1", -2000, 3000)); !errors.Is(err, store.ErrAdjustmentAlreadyMade) {
				t.Errorf("another key: %v", err)
			}
			if _, total, err := r.ListAdjustments(t.Context(), "", store.ListPosition{}, 10); err != nil || total != 1 {
				t.Errorf("total = %d, %v", total, err)
			}
		})
	}
}

type payoutRequester interface {
	RequestPayoutTx(ctx context.Context, p store.PayoutRequest) (store.PayoutRequest, error)
}

func askPayout(t *testing.T, wallet payoutRequester, sellerID string, amount int64) string {
	t.Helper()
	p, err := wallet.RequestPayoutTx(context.Background(), store.PayoutRequest{
		ID: uuid.NewString(), SellerID: sellerID, Amount: amount, BankCode: "VCB", AccountNumber: "100001", AccountName: "A",
		Status: store.PayoutStatusPending, CreatedAt: time.Now(), IdempotencyKey: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

type payoutResolver interface {
	ResolvePayoutTx(ctx context.Context, id string, d store.PayoutDecision) (store.PayoutResolution, error)
}

func payoutNotSent(t *testing.T, wallet payoutResolver, id string) {
	t.Helper()
	if _, err := wallet.ResolvePayoutTx(context.Background(), id, fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_NOT_SENT)); err != nil {
		t.Fatal(err)
	}
}

const (
	entryRule  = "settlement_entry"
	shareRule  = "cod_share"
	undoRule   = "undo_batch"
	zeroRule   = "order_zero"
	payoutRule = "payout_entry"
)

func subject(rule, id string) store.ReconciliationSubject {
	return store.ReconciliationSubject{Rule: rule, ID: id}
}

func seen(rule, id string) fake.Item {
	now := time.Now()
	return fake.Item{Rule: rule, ID: id, Ours: "ours", Theirs: "theirs", FirstSeen: now.Add(-48 * time.Hour), LastSeen: now.Add(-24 * time.Hour)}
}

func comparedAt(it fake.Item, sellerID string, amount int64, at time.Duration) fake.Item {
	order, _, _ := strings.Cut(it.ID, "/")
	if it.Rule == payoutRule {
		order = ""
	}
	it.Amount = &fake.Amount{Ours: it.Ours, Theirs: it.Theirs, SellerID: sellerID, OrderID: order, Amount: amount, ComparedAt: time.Now().Add(at)}
	return it
}

func ofItem(key, sellerID, rule, id string, amount, balance int64, also ...store.ReconciliationSubject) store.AdjustmentAsked {
	in := ofBatch(key, sellerID, "", amount, balance)
	in.Item, in.AlsoSettles = subject(rule, id), also
	return in
}

func ofMoney(key, sellerID string, reason paymentv1.AdjustmentReason, amount, balance int64) store.AdjustmentAsked {
	return store.AdjustmentAsked{Key: key, SellerID: sellerID, Amount: amount, Reason: reason, ExpectedBalance: balance, RequestedBy: "fp"}
}

func (r correctionRig) refused(t *testing.T, want error, in store.AdjustmentAsked) {
	t.Helper()
	before := r.balance(t, in.SellerID)
	if _, err := r.CreateAdjustment(t.Context(), in); !errors.Is(err, want) {
		t.Errorf("%s: err = %v, want %v", in.Key, err, want)
	}
	if after := r.balance(t, in.SellerID); after != before {
		t.Errorf("%s: a refused call moved the balance from %d to %d", in.Key, before, after)
	}
}

func (r correctionRig) booked(t *testing.T, in store.AdjustmentAsked) store.AdjustmentResult {
	t.Helper()
	out, err := r.CreateAdjustment(t.Context(), in)
	if err != nil {
		t.Fatalf("%s: %v", in.Key, err)
	}
	return out
}

func forBoth(t *testing.T, test func(t *testing.T, r correctionRig)) {
	t.Helper()
	for name, open := range bothCorrections {
		t.Run(name, func(t *testing.T) { test(t, open(t)) })
	}
}

func TestOnlyAKnownTargetOfTheSellerIsCorrected(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 5000), storetest.Sale("o2", "T", 5000),
			books.PayoutUnclaimedBatch("gone", "S", 10))
		r.item(t, seen(entryRule, "o2"))
		young := seen(shareRule, "o1")
		young.LastSeen = young.FirstSeen.Add(time.Minute)
		r.item(t, young)
		done := seen(zeroRule, "o1")
		done.Resolved = true
		r.item(t, done)
		r.item(t, seen(payoutRule, "nobody"))

		for _, in := range []store.AdjustmentAsked{
			ofBatch("no-batch", "S", "sale:none", -1, 5000),
			ofBatch("of-another", "S", "sale:o2", -1, 5000),
			ofBatch("no-seller-entry", "S", "payout:gone:back", -1, 5000),
			ofItem("no-item", "S", entryRule, "o9", -1, 5000),
			ofItem("not-his", "S", entryRule, "o2", -1, 5000),
			ofItem("one-run", "S", shareRule, "o1", -1, 5000),
			ofItem("resolved", "S", zeroRule, "o1", -1, 5000),
			ofItem("not-his-payout", "S", payoutRule, "nobody", -1, 5000),
		} {
			r.refused(t, store.ErrAdjustmentTarget, in)
		}
		for in, want := range map[*store.AdjustmentAsked]bool{
			{CorrectsBatchID: "sale:o1"}:     true,
			{CorrectsBatchID: "sale:none"}:   false,
			{Item: subject(entryRule, "o2")}: true,
			{Item: subject(entryRule, "o9")}: false,
			{Item: subject(zeroRule, "o1")}:  true,
		} {
			if got, err := r.TargetExists(t.Context(), *in); err != nil || got != want {
				t.Errorf("target %+v exists = %t, %v", *in, got, err)
			}
		}
	})
}

func TestADebtReasonNeedsASellerWithEntries(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 5000), storetest.Sale("o2", "erased", 5000),
			books.PayoutUnclaimedBatch("gone", "no-entry", 10))
		r.erase(t, "erased")
		for _, reason := range []paymentv1.AdjustmentReason{debtRepaid, writtenOff} {
			for seller, want := range map[string]bool{"S": true, "erased": true, "no-entry": false, "nobody": false} {
				if got, err := r.TargetExists(t.Context(), ofMoney("k", seller, reason, 1, 0)); err != nil || got != want {
					t.Errorf("%v of %s exists = %t, %v, want %t", reason, seller, got, err, want)
				}
			}
		}
	})
}

func TestAMissingBookingIsNotCorrected(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o0", "S", 100))
		for _, o := range []string{"o1", "o2", "o3"} {
			r.release(t, o, "T", 100)
		}
		r.undo(t, "o1", "u0", "S", true)
		r.item(t, seen(entryRule, "o4"))
		r.undo(t, "o4", "u1", "S", false)
		r.item(t, seen(shareRule, "o4"))
		r.item(t, seen(undoRule, "o4/u1"))
		r.refused(t, store.ErrAdjustmentBookingMissing, ofItem("k1", "S", entryRule, "o4", 1, 100))
		r.refused(t, store.ErrAdjustmentBookingMissing, ofItem("k2", "S", shareRule, "o4", 1, 100))
		r.refused(t, store.ErrAdjustmentBookingMissing, ofItem("k3", "S", undoRule, "o4/u1", 1, 100))

		r.item(t, seen(undoRule, "o1/u0"))
		r.booked(t, ofItem("k4", "S", undoRule, "o1/u0", 1, 100))
		r.codSale(t, "o5", "S")
		r.item(t, seen(shareRule, "o5"))
		r.booked(t, ofItem("k5", "S", shareRule, "o5", 1, 101))
	})
}

func TestWhatACorrectionSettles(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 5000), storetest.Sale("o2", "S", 5000), books.PayoutBatch("p", "S", 100))
		r.undo(t, "o1", "u1", "S", true)
		r.item(t, seen(entryRule, "o1"))
		r.item(t, seen(undoRule, "o1/u1"))
		r.item(t, seen(entryRule, "o2"))

		r.refused(t, store.ErrAdjustmentTarget, ofItem("other-order", "S", entryRule, "o1", -1, 9900, subject(entryRule, "o2")))
		payoutWithItem := ofBatch("payout-with-item", "S", "payout:p", -1, 9900)
		payoutWithItem.AlsoSettles = []store.ReconciliationSubject{subject(entryRule, "o1")}
		r.refused(t, store.ErrAdjustmentTarget, payoutWithItem)

		asked := ofItem("k1", "S", entryRule, "o1", -10, 9900, subject(undoRule, "o1/u1"))
		got := r.booked(t, asked)
		want := []store.ReconciliationSubject{subject(entryRule, "o1"), subject(undoRule, "o1/u1")}
		if !slices.Equal(got.Settled, want) || got.OrderID != "o1" || got.Item != asked.Item {
			t.Errorf("settled %+v of %+v", got.Settled, got.Adjustment)
		}
		again := r.booked(t, asked)
		if !again.AlreadyBooked || again.ID != got.ID || !slices.Equal(again.Settled, want) {
			t.Errorf("repeat = %+v", again)
		}
		fewer := asked
		fewer.AlsoSettles = nil
		r.refused(t, store.ErrAdjustmentKeyTaken, fewer)

		byLine := ofBatch("k2", "S", "sale:o2", -10, 9890)
		byLine.AlsoSettles = []store.ReconciliationSubject{subject(entryRule, "o2")}
		line := r.booked(t, byLine)
		if want := []store.ReconciliationSubject{subject(entryRule, "o2")}; !slices.Equal(line.Settled, want) {
			t.Errorf("the line settled %+v", line.Settled)
		}
		byLine.AlsoSettles = nil
		if again := r.booked(t, byLine); !again.AlreadyBooked || !slices.Equal(again.Settled, line.Settled) {
			t.Errorf("repeat of the line = %+v", again)
		}
		if got := r.booked(t, ofBatch("k3", "S", "payout:p", -10, 9880)); len(got.Settled) != 0 || got.OrderID != "" {
			t.Errorf("a line without an item = %+v", got)
		}
	})
}

func TestEachThingIsCorrectedOnce(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 5000), storetest.Sale("o2", "S", 5000))
		r.item(t, seen(entryRule, "o1"))
		first := r.booked(t, ofItem("k1", "S", entryRule, "o1", -10, 10000))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofItem("k2", "S", entryRule, "o1", -10, 9990))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofBatch("k3", "S", "sale:o1", -10, 9990))

		changed := seen(entryRule, "o1")
		changed.Ours = "another"
		r.item(t, comparedAt(changed, "S", -5, -time.Hour))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofItem("k4", "S", entryRule, "o1", -5, 9990))
		r.item(t, comparedAt(changed, "S", -5, time.Hour))
		r.booked(t, ofItem("k5", "S", entryRule, "o1", -5, 9990))

		r.booked(t, ofBatch("k6", "S", "adjustment:"+first.ID, 10, 9985))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofBatch("k7", "S", "adjustment:"+first.ID, 10, 9995))

		r.item(t, seen(entryRule, "o2"))
		r.booked(t, ofBatch("k8", "S", "sale:o2", -1, 9995))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofItem("k9", "S", entryRule, "o2", -1, 9994))
	})
}

func TestACorrectedPayoutWaitsForTheNextComparison(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.release(t, "o1", "S", 5000)
		id := r.payout(t, "S", 1000)
		r.item(t, comparedAt(seen(payoutRule, id), "S", -1, -time.Hour))
		r.booked(t, ofBatch("k1", "S", "payout:"+id, -1, 4000))
		changed := seen(payoutRule, id)
		changed.Ours = "another"
		r.item(t, comparedAt(changed, "S", -1, -time.Hour))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofItem("k2", "S", payoutRule, id, -1, 3999))
		r.item(t, comparedAt(changed, "S", -1, time.Hour))
		r.booked(t, ofItem("k3", "S", payoutRule, id, -1, 3999))
	})
}

func TestOrderZeroComesLast(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 5000))
		r.item(t, seen(zeroRule, "o1"))
		r.item(t, seen(entryRule, "o1"))
		r.refused(t, store.ErrAdjustmentOtherItemOpen, ofItem("k1", "S", zeroRule, "o1", -1, 5000))
		r.refused(t, store.ErrAdjustmentOtherItemOpen, ofItem("k2", "S", zeroRule, "o1", -1, 5000, subject(entryRule, "o1")))

		r.item(t, comparedAt(seen(entryRule, "o1"), "S", 0, -time.Hour))
		got := r.booked(t, ofItem("k3", "S", zeroRule, "o1", -1, 5000))
		if len(got.Settled) != 0 || got.Item != subject(zeroRule, "o1") {
			t.Errorf("order_zero = %+v", got)
		}
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofItem("k4", "S", zeroRule, "o1", -1, 4999))
		r.item(t, comparedAt(seen(zeroRule, "o1"), "S", -1, time.Hour))
		r.booked(t, ofItem("k5", "S", zeroRule, "o1", -1, 4999))
	})
}

func (r correctionRig) says(t *testing.T, in store.AdjustmentAsked, key, want string) {
	t.Helper()
	_, err := r.CreateAdjustment(t.Context(), in)
	wantFact(t, err, key, want)
}

func wantFact(t *testing.T, err error, key, want string) {
	t.Helper()
	var refused *store.Refused
	if !errors.As(err, &refused) || refused.Facts[key] != want {
		t.Errorf("err = %v, want the %s %s", err, key, want)
	}
}

func TestTheBalanceThatStaffSawIsTheLastCheck(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 5000))
		r.refused(t, store.ErrAdjustmentBalanceChanged, ofBatch("wrong", "S", "sale:o1", -1, 4999))
		r.refused(t, store.ErrAdjustmentBalanceChanged, ofMoney("repaid", "S", debtRepaid, 1, 0))
		r.refused(t, store.ErrAdjustmentBalanceChanged, ofMoney("off", "S", writtenOff, 1, 4999))
		r.says(t, ofMoney("stale", "S", writtenOff, 1, 4999), "balance", "5000")
		r.refused(t, store.ErrAdjustmentTarget, ofBatch("no-target", "S", "sale:none", -1, 1))
		r.booked(t, ofBatch("k1", "S", "sale:o1", -1, 5000))
		r.refused(t, store.ErrAdjustmentAlreadyMade, ofBatch("k2", "S", "sale:o1", -1, 1))
		r.release(t, "o9", "S", 10)
		r.payout(t, "S", 1)
		r.refused(t, store.ErrAdjustmentPayoutOpen, ofMoney("open", "S", writtenOff, 1, 1))
	})
}

func TestARepaymentAndAWriteOff(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, took("u1", "S", "o1", 300))
		r.refused(t, store.ErrAdjustmentAboveDebt, ofMoney("too-much", "S", writtenOff, 301, -300))
		r.says(t, ofMoney("too-much-2", "S", writtenOff, 301, -300), "debt", "300")
		if rows := r.debts(t, "S"); len(rows) != 0 {
			t.Errorf("a refusal left the row %+v", rows)
		}
		r.booked(t, ofMoney("part", "S", writtenOff, 100, -300))
		if rows := r.debts(t, "S"); len(rows) != 1 || rows[0].ClosedAt != nil || rows[0].PeakAmount != 300 {
			t.Errorf("rows = %+v", rows)
		}
		got := r.booked(t, ofMoney("over", "S", debtRepaid, 500, -200))
		if r.balance(t, "S") != 300 || got.OrderID != "" {
			t.Errorf("balance %d, %+v", r.balance(t, "S"), got)
		}
		if rows := r.debts(t, "S"); len(rows) != 1 || rows[0].ClosedAt == nil {
			t.Errorf("rows = %+v", rows)
		}
		r.booked(t, ofMoney("without-a-debt", "S", debtRepaid, 50, 300))
		r.refused(t, store.ErrAdjustmentAboveDebt, ofMoney("no-debt", "S", writtenOff, 1, 350))
		want := []paymentv1.SellerBalanceChange{corrected, debtClosed, corrected}
		if told := r.told(); !slices.Equal(kinds(told), want) || told[1].Reason != debtRepaid {
			t.Errorf("told %+v", told)
		}
	})
}

func TestAnErasedSellerAndHisCorrections(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 100), took("u1", "S", "o1", 400))
		r.erase(t, "S")
		r.refused(t, store.ErrAdjustmentSellerErased, ofBatch("up", "S", "undo:u1", 400, -300))
		r.refused(t, store.ErrAdjustmentSellerErased, ofMoney("above", "S", debtRepaid, 301, -300))
		r.booked(t, ofBatch("down", "S", "sale:o1", -100, -300))
		r.booked(t, ofMoney("debt", "S", debtRepaid, 150, -400))
		r.booked(t, ofMoney("rest", "S", writtenOff, 250, -250))
		r.refused(t, store.ErrAdjustmentSellerErased, ofMoney("at-zero", "S", debtRepaid, 1, 0))
		if told := r.told(); len(told) != 0 {
			t.Errorf("told %+v", told)
		}
	})
}

func TestTwoCorrectionsAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		one, two store.AdjustmentAsked
		want     error
	}{
		"one batch":    {ofBatch("a", "S", "sale:o1", -1, 5000), ofBatch("b", "S", "sale:o1", -1, 5000), store.ErrAdjustmentAlreadyMade},
		"one item":     {ofItem("a", "S", entryRule, "o1", -1, 5000), ofItem("b", "S", entryRule, "o1", -1, 5000), store.ErrAdjustmentAlreadyMade},
		"one transfer": {ofMoney("a", "S", debtRepaid, 1, 5000), ofMoney("b", "S", debtRepaid, 1, 5000), store.ErrAdjustmentBalanceChanged},
		"one key":      {ofMoney("a", "S", debtRepaid, 1, 5000), ofMoney("a", "T", debtRepaid, 1, 0), store.ErrAdjustmentKeyTaken},
	} {
		t.Run(name, func(t *testing.T) {
			r := postgresCorrections(t)
			r.seed(t, storetest.Sale("o1", "S", 5000))
			r.item(t, seen(entryRule, "o1"))
			errs := make(chan error, 2)
			for _, in := range []store.AdjustmentAsked{c.one, c.two} {
				go func() {
					_, err := r.CreateAdjustment(context.Background(), in)
					errs <- err
				}()
			}
			first, second := <-errs, <-errs
			if first != nil {
				first, second = second, first
			}
			if first != nil || !errors.Is(second, c.want) {
				t.Errorf("errors %v and %v", first, second)
			}
		})
	}
}

func TestAFailedOutboxWriteKeepsNothing(t *testing.T) {
	r := postgresCorrections(t)
	r.seed(t, storetest.Sale("o1", "S", 5000))
	broken := store.NewPostgresCorrections(r.pool, store.NewSellerMoney(newOutbox(t, r.pool), store.SellerMoneyRows{
		Balance: func(store.BalanceChange) (outbox.Row, error) { return outbox.Row{}, errors.New("no row") },
	}))
	if _, err := broken.CreateAdjustment(t.Context(), ofBatch("k", "S", "sale:o1", -6000, 5000)); err == nil {
		t.Fatal("want an error")
	}
	var adjustments, debts int
	if err := r.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM wallet_adjustments), (SELECT count(*) FROM seller_debts)`).
		Scan(&adjustments, &debts); err != nil {
		t.Fatal(err)
	}
	if adjustments != 0 || debts != 0 || r.balance(t, "S") != 5000 {
		t.Errorf("adjustments %d, debts %d", adjustments, debts)
	}
}
