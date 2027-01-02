package reconcile_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

type walletRig struct {
	*moneyRig
	job         *job.Job
	now         time.Time
	corrections *store.PostgresCorrections
	keys        int
}

func newWalletRig(t *testing.T) *walletRig {
	t.Helper()
	r := &walletRig{moneyRig: newMoneyRig(t), now: time.Now()}
	r.corrections = store.NewPostgresCorrections(r.pool, storetest.Money(r.pool))
	j, err := job.New(job.Options{
		Pool: r.pool, Rules: reconcile.Rules, Check: reconcile.Money(r.book, store.NewReconcileBooks(r.pool)),
		Now: func() time.Time { return r.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.job = j
	return r
}

func (r *walletRig) runIn(p job.Period) []job.Difference {
	r.t.Helper()
	r.now = r.now.Add(job.ConfirmAfter + time.Minute)
	found, err := r.job.Run(r.t.Context(), p)
	if err != nil {
		r.t.Fatal(err)
	}
	return found
}

func (r *walletRig) run() []job.Difference {
	r.t.Helper()
	return r.runIn(job.Period{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)})
}

func (r *walletRig) twice() []job.Difference {
	r.t.Helper()
	r.run()
	return r.run()
}

func subjectsOf(found []job.Difference, rules ...string) []job.Subject {
	var out []job.Subject
	for _, d := range found {
		if len(rules) == 0 || slices.Contains(rules, d.Rule) {
			out = append(out, d.Subject)
		}
	}
	slices.SortFunc(out, func(a, b job.Subject) int { return strings.Compare(a.Rule+" "+a.ID, b.Rule+" "+b.ID) })
	return out
}

func (r *walletRig) reports(found []job.Difference, want []job.Subject, rules ...string) {
	r.t.Helper()
	got := subjectsOf(found, rules...)
	slices.SortFunc(want, func(a, b job.Subject) int { return strings.Compare(a.Rule+" "+a.ID, b.Rule+" "+b.ID) })
	if !slices.Equal(got, want) {
		r.t.Fatalf("found %v, want %v", got, want)
	}
}

func difference(t *testing.T, found []job.Difference, s job.Subject) job.Difference {
	t.Helper()
	var out []job.Difference
	for _, d := range found {
		if d.Subject == s {
			out = append(out, d)
		}
	}
	if len(out) != 1 {
		t.Fatalf("%v has %d differences, want 1: %v", s, len(out), found)
	}
	return out[0]
}

func (r *walletRig) sell(id, seller string, a amounts) *orderv1.OrderMoney {
	r.t.Helper()
	o := r.order(id, orderCompleted, a)
	o.SellerId = seller
	r.payment(id, a.money, a.xu, store.PaymentStatusPaid)
	r.write(saleOf(o, false).Batch())
	return o
}

func (r *walletRig) balance(seller string) int64 {
	r.t.Helper()
	var sum int64
	if err := r.pool.QueryRow(r.t.Context(), `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries
		WHERE account = 'seller' AND owner_id = $1`, seller).Scan(&sum); err != nil {
		r.t.Fatal(err)
	}
	return sum
}

func (r *walletRig) ask(seller string, amount int64) store.AdjustmentAsked {
	r.t.Helper()
	r.keys++
	return store.AdjustmentAsked{
		Key: "k" + strconv.Itoa(r.keys), SellerID: seller, Amount: amount, ExpectedBalance: r.balance(seller), RequestedBy: "fp",
		Reason: paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING,
	}
}

func settling(s job.Subject) store.ReconciliationSubject {
	return store.ReconciliationSubject{Rule: s.Rule, ID: s.ID}
}

func (r *walletRig) itemAsked(seller string, amount int64, item job.Subject, also ...job.Subject) store.AdjustmentAsked {
	r.t.Helper()
	in := r.ask(seller, amount)
	in.Item = settling(item)
	for _, s := range also {
		in.AlsoSettles = append(in.AlsoSettles, settling(s))
	}
	return in
}

func (r *walletRig) lineAsked(seller string, amount int64, batchID string) store.AdjustmentAsked {
	r.t.Helper()
	in := r.ask(seller, amount)
	in.CorrectsBatchID = batchID
	return in
}

func (r *walletRig) correct(in store.AdjustmentAsked) store.AdjustmentResult {
	r.t.Helper()
	out, err := r.corrections.CreateAdjustment(r.t.Context(), in)
	if err != nil {
		r.t.Fatalf("correct %s%v by %d: %v", in.CorrectsBatchID, in.Item, in.Amount, err)
	}
	return out
}

func (r *walletRig) refused(in store.AdjustmentAsked, want error) {
	r.t.Helper()
	var before, after int
	count := `SELECT (SELECT count(*) FROM wallet_adjustments) + (SELECT count(*) FROM wallet_adjustment_items)`
	if err := r.pool.QueryRow(r.t.Context(), count).Scan(&before); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.corrections.CreateAdjustment(r.t.Context(), in); !errors.Is(err, want) {
		r.t.Errorf("correct %s%v by %d: %v, want %v", in.CorrectsBatchID, in.Item, in.Amount, err, want)
	}
	if err := r.pool.QueryRow(r.t.Context(), count).Scan(&after); err != nil || after != before {
		r.t.Errorf("a refused correction wrote %d rows, %v", after-before, err)
	}
}

func (r *walletRig) list(seller string) []store.OpenItem {
	r.t.Helper()
	items, _, err := r.corrections.ListOpenItems(r.t.Context(), store.ItemFilter{SellerID: seller}, store.ListPosition{}, 100)
	if err != nil {
		r.t.Fatal(err)
	}
	return items
}

func (r *walletRig) proposes(seller string, s job.Subject, want int64) {
	r.t.Helper()
	for _, it := range r.list(seller) {
		if it.ReconciliationSubject == settling(s) {
			if it.Amount != want || it.CompareAgain {
				r.t.Errorf("%v proposes %d (compare again %t), want %d", s, it.Amount, it.CompareAgain, want)
			}
			return
		}
	}
	r.t.Errorf("%v is not in the list of %s: %+v", s, seller, r.list(seller))
}

func settlementOf(order string) job.Subject { return subject(reconcile.RuleSettlementEntry, order) }

func zeroOf(order string) job.Subject { return subject(reconcile.RuleOrderZero, order) }

func returnOf(id string, value int64) part {
	return part{id: id, kind: kindReturn, channel: viaProvider, bearer: bySeller, goods: value, money: value}
}

func wholeReturn(id string, value int64) part {
	p := returnOf(id, value)
	p.allGoods = true
	return p
}

func (r *walletRig) oneDongLeft(order, seller string) {
	r.t.Helper()
	o := r.sell(order, seller, simple(500000))
	r.booked(o, wholeReturn("return:"+order, 500000))
	r.shift("undo:return:"+order, books.BuyerMoney, books.Seller, 1)
}

func TestTheSellerKeepsTheShippingThatWasNotUndone(t *testing.T) {
	r := newWalletRig(t)
	noFee := func(id string, money int64) part {
		return part{
			id: id, kind: kindReturn, channel: viaProvider, bearer: bySeller, goods: 397000, money: money - 32000, xu: 37000,
			voucher: 50000, voucherGoods: 50000, allGoods: true,
		}
	}
	kept := r.sell("kept", "s-kept", planOrder)
	r.booked(kept, noFee("return:k", 392000))

	given := r.sell("goodwill", "s-goodwill", planOrder)
	r.booked(given, firstReturn.named("return:g1"))
	r.write(r.booked(given, goodwill.named("rpc:g2").agora()).Compensation(21393))
	rest := restReturn.named("return:g3")
	rest.shipping, rest.money = 0, rest.money-32000
	r.booked(given, rest)

	cash := r.cashOrder("cash", orderCompleted, planOrder)
	cash.SellerId = "s-cash"
	r.codSale(cash)
	r.booked(cash, part{
		id: "return:c", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 397000, money: 362760, xu: 34240,
		voucher: 50000, voucherGoods: 50000, allGoods: true,
	})

	free := r.sell("voucher", "s-voucher", amounts{items: 100000, shipping: 30000, voucher: 130000, voucherGoods: 100000})
	r.booked(free, part{id: "return:v", kind: kindReturn, channel: viaProvider, bearer: bySeller, voucher: 100000, voucherGoods: 100000, allGoods: true})

	fifth := r.sell("fifth", "s-fifth", planOrder)
	r.booked(fifth, noFee("return:f", 392000))
	r.shift("undo:return:f", books.Seller, books.BuyerMoney, 1)

	for seller, want := range map[string]int64{"s-kept": 32000, "s-goodwill": 53393, "s-cash": 2760, "s-voucher": 30000, "s-fifth": 31999} {
		if got := r.balance(seller); got != want {
			t.Errorf("%s ends with %d, want %d", seller, got, want)
		}
	}
	found := r.twice()
	r.reports(found, []job.Subject{zeroOf("fifth")}, reconcile.RuleOrderZero)
	r.reports(found, []job.Subject{batchOf("fifth", "return:f"), zeroOf("fifth")})
	r.proposes("s-fifth", zeroOf("fifth"), 1)

	r.correct(r.itemAsked("s-fifth", 1, batchOf("fifth", "return:f")))
	r.reports(r.run(), nil)
}

func TestACorrectionWithoutItsBatchIsFound(t *testing.T) {
	r := newWalletRig(t)
	row := func(id, order string, amount int64) {
		r.exec(`INSERT INTO wallet_adjustments (id, idempotency_key, seller_id, order_id, amount, reason, reconciliation_rule,
			reconciliation_subject, requested_by) VALUES ($1, $1, 's', $2, $3, 'wrong_booking', 'settlement_entry', 'x', 'fp')`,
			id, order, amount)
	}
	row("none", "o1", 10)
	row("amount", "o1", 10)
	r.write(books.CorrectionBatch(books.KindAdjustment, "amount", "s", "o1", 5), true)
	row("order", "o1", 10)
	r.write(books.CorrectionBatch(books.KindAdjustment, "order", "s", "o2", 10), true)
	r.write(books.CorrectionBatch(books.KindRepayment, "norow", "s", "", 10), true)
	row("good", "o1", 10)
	r.write(books.CorrectionBatch(books.KindAdjustment, "good", "s", "o1", 10), true)

	adjustment := func(id string) job.Subject { return subject(reconcile.RuleAdjustmentEntry, id) }
	want := []job.Subject{adjustment("none"), adjustment("amount"), adjustment("order"), adjustment("norow")}
	found := r.twice()
	r.reports(found, want)
	if d := difference(t, found, adjustment("none")); d.Theirs != "no batch" {
		t.Errorf("without its batch: %q, %q", d.Ours, d.Theirs)
	}
	if d := difference(t, found, adjustment("norow")); d.Ours != "no row" {
		t.Errorf("without its row: %q, %q", d.Ours, d.Theirs)
	}
	old := job.Period{From: time.Now().Add(-48 * time.Hour), To: time.Now().Add(-47 * time.Hour)}
	r.reports(r.runIn(old), want)
}

func TestACorrectionBringsItsOrder(t *testing.T) {
	r := newWalletRig(t)
	o := r.sell("old", "s", simple(500000))
	r.booked(o, wholeReturn("return:old", 500000))
	r.book.changed = nil
	var since time.Time
	if err := r.pool.QueryRow(t.Context(), `SELECT clock_timestamp()`).Scan(&since); err != nil {
		t.Fatal(err)
	}
	period := job.Period{From: since, To: since.Add(time.Hour)}
	r.reports(r.runIn(period), nil)

	r.correct(r.lineAsked("s", -5000, "sale:old"))

	r.reports(r.runIn(period), []job.Subject{zeroOf("old")})
}

func TestADebtThatDoesNotFitIsFound(t *testing.T) {
	r := newWalletRig(t)
	took := func(seller string, amount int64) string {
		id := "p-" + seller
		r.write(books.PayoutBatch(id, seller, amount), true)
		return "payout:" + id
	}
	debt := func(id, seller, batch string, peak int64) {
		r.exec(`INSERT INTO seller_debts (id, seller_id, cause, cause_batch_id, peak_amount, opened_at)
			VALUES ($1, $2, 'refund', $3, $4, now())`, id, seller, batch, peak)
	}
	bare := took("bare", 10000)
	debt("low", "low", took("low", 5000), 4000)
	debt("over", "over", took("over", 5000), 5000)
	r.write(books.Sale{OrderID: "over", SellerID: "over", Money: 10000}.Batch())
	debt("fits", "fits", took("fits", 5000), 5000)

	without, low := subject(reconcile.RuleSellerDebt, bare), subject(reconcile.RuleSellerDebt, "low")
	want := []job.Subject{without, low, subject(reconcile.RuleSellerDebt, "over")}
	first := r.run()
	r.reports(first, want)
	r.write(books.Sale{OrderID: "bare", SellerID: "bare", Money: 5000}.Batch())
	second := r.run()
	r.reports(second, want)
	if d := difference(t, second, without); d.Ours != "balance of -5000" || d.Theirs != "no open debt" {
		t.Errorf("without a debt: %q, %q", d.Ours, d.Theirs)
	}
	if d := difference(t, second, low); d.Theirs != "open debt with a peak of 4000" {
		t.Errorf("a low peak: %q, %q", d.Ours, d.Theirs)
	}
}

func TestMoneyOfAnErasedAccountIsFound(t *testing.T) {
	r := newWalletRig(t)
	r.write(books.Sale{OrderID: "gone", SellerID: "gone", Money: 5000}.Batch())
	r.exec(`INSERT INTO erased_accounts (user_id) VALUES ('gone')`)
	left := subject(reconcile.RuleErasedWallet, "sale:gone")
	found := r.twice()
	r.reports(found, []job.Subject{left})
	if d := difference(t, found, left); d.Ours != "balance of 5000" || d.Theirs != "0, the account is erased" {
		t.Errorf("texts = %q, %q", d.Ours, d.Theirs)
	}

	r.correct(r.lineAsked("gone", -5000, "sale:gone"))

	r.reports(r.run(), nil)
}

func TestNoTextNamesASeller(t *testing.T) {
	r := newWalletRig(t)
	const prefix = "person-"
	named := func(id string, status orderv1.OrderStatus, a amounts) *orderv1.OrderMoney {
		o := r.order(id, status, a)
		o.SellerId = prefix + id
		return o
	}
	named("unpaid", orderPaid, simple(1000))
	named("behind", orderPending, simple(1000))
	r.payment("behind", 1000, 0, store.PaymentStatusPaid)
	wrong := r.sell("wrong", prefix+"booked", simple(1000))
	wrong.SellerId = prefix + "ordered"
	cash := r.cashOrder("cash", orderCompleted, amounts{items: 1000, xu: 400, money: 600})
	cash.SellerId = prefix + "cash"
	r.codSale(cash)
	cash.SellerId = prefix + "cash-ordered"
	r.undo(r.sell("unbooked", prefix+"unbooked", simple(1000)), returnOf("return:u", 500))
	r.forget("return:u")
	r.undo(r.sell("sent", prefix+"sent", simple(1000)), returnOf("return:s", 500))
	r.exec(`UPDATE payment_undos SET transfer_state = 'nothing_to_send' WHERE undo_id = 'return:s'`)
	zero := r.sell("zero", prefix+"zero", simple(1000))
	r.booked(zero, wholeReturn("return:z", 1000))
	r.shift("undo:return:z", books.BuyerMoney, books.Seller, 1)
	r.release(r.sell("released", prefix+"released", simple(1000)))
	r.book.byID["released"].ReturnsClosedAt = nil
	r.exec(`INSERT INTO ledger_batches (batch_id, kind, seller_id, reference_id) VALUES ('fee:subscription:empty', 'fee', $1, 'empty')`,
		prefix+"empty")
	r.exec(`INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status)
		VALUES ('asked', $1, 10, 'VCB', '100001', 'A', $2)`, prefix+"payout", int32(store.PayoutStatusPending))
	r.write(books.CorrectionBatch(books.KindAdjustment, "norow", prefix+"norow", "", 10), true)
	r.write(books.PayoutBatch("debt", prefix+"debt", 10), true)
	r.exec(`INSERT INTO erased_accounts (user_id) VALUES ($1)`, prefix+"norow")
	owed := r.cashOrder("owed", orderShipped, simple(1000))
	owed.SellerId = prefix + "owed"
	r.undo(owed, part{id: "return:owed", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500})
	r.ruled(owed, "return:owed")
	r.debt("return:owed", 499)

	found := r.run()
	for _, rule := range reconcile.Rules {
		if len(subjectsOf(found, rule)) == 0 {
			t.Errorf("the rule %s found nothing", rule)
		}
	}
	for _, d := range found {
		if text := d.ID + " " + d.Ours + " " + d.Theirs; strings.Contains(text, prefix) {
			t.Errorf("%s names a seller: %s", d.Rule, text)
		}
	}
	if d := difference(t, found, settlementOf("wrong")); !strings.Contains(d.Ours, "of another seller") {
		t.Errorf("the wrong sale reads %q", d.Ours)
	}
}

func (r *walletRig) twoUndos(order, seller string, first, second int64) (job.Subject, job.Subject) {
	r.t.Helper()
	o := r.sell(order, seller, simple(500000))
	a, b := "return:"+order+"1", "return:"+order+"2"
	r.booked(o, returnOf(a, 100000))
	r.booked(o, returnOf(b, 100000))
	if first != 0 {
		r.shift("undo:"+a, books.Seller, books.BuyerMoney, first)
	}
	if second != 0 {
		r.shift("undo:"+b, books.Seller, books.BuyerMoney, second)
	}
	return batchOf(order, a), batchOf(order, b)
}

func TestAnItemWaitsForTheNextComparison(t *testing.T) {
	r := newWalletRig(t)
	first, second := r.twoUndos("o", "s", 10000, 500)
	r.twice()

	r.correct(r.itemAsked("s", 10000, first))
	r.refused(r.itemAsked("s", 500, second), store.ErrAdjustmentAlreadyMade)
	r.run()
	r.correct(r.itemAsked("s", 500, second))
}

func TestALineCorrectedBeforeItsItemIsNotBookedTwice(t *testing.T) {
	r := newWalletRig(t)
	for _, seller := range []string{"right", "rest"} {
		r.sell(seller, seller, simple(500000))
		r.shift("sale:"+seller, books.Commission, books.Seller, 1000)
	}
	r.correct(r.lineAsked("right", -1000, "sale:right"))
	r.correct(r.lineAsked("rest", -900, "sale:rest"))

	first := r.run()
	r.reports(first, []job.Subject{settlementOf("rest")})
	r.reports(r.run(), []job.Subject{settlementOf("rest")})
	if items := r.list("right"); len(items) != 0 {
		t.Errorf("the list = %+v", items)
	}
	r.refused(r.itemAsked("right", -1000, settlementOf("right")), store.ErrAdjustmentTarget)
	r.proposes("rest", settlementOf("rest"), -100)
	r.correct(r.itemAsked("rest", -100, settlementOf("rest")))
	r.refused(r.itemAsked("rest", -100, settlementOf("rest")), store.ErrAdjustmentAlreadyMade)
	for _, seller := range []string{"right", "rest"} {
		if got := r.balance(seller); got != 475000 {
			t.Errorf("%s has %d", seller, got)
		}
	}
}

func TestOneFaultIsNotBookedThroughTheOrderToo(t *testing.T) {
	r := newWalletRig(t)
	r.oneDongLeft("o", "s")
	undo := batchOf("o", "return:o")
	r.reports(r.twice(), []job.Subject{undo, zeroOf("o")})

	r.refused(r.itemAsked("s", -1, zeroOf("o")), store.ErrAdjustmentOtherItemOpen)
	r.refused(r.itemAsked("s", -1, zeroOf("o"), undo), store.ErrAdjustmentOtherItemOpen)
	r.correct(r.itemAsked("s", -1, undo))
	r.reports(r.run(), nil)
	r.refused(r.itemAsked("s", -1, undo), store.ErrAdjustmentTarget)
	r.refused(r.itemAsked("s", -1, zeroOf("o")), store.ErrAdjustmentTarget)
	if got := r.balance("s"); got != 0 {
		t.Errorf("balance = %d", got)
	}
}

func TestACorrectedItemCloses(t *testing.T) {
	r := newWalletRig(t)
	r.sell("o", "s", simple(500000))
	r.shift("sale:o", books.Commission, books.Seller, 1000)
	r.twice()

	got := r.correct(r.itemAsked("s", -1000, settlementOf("o")))
	if !slices.Equal(got.Settled, []store.ReconciliationSubject{settling(settlementOf("o"))}) {
		t.Errorf("settled = %v", got.Settled)
	}
	r.reports(r.run(), nil)
	open, err := r.job.Open(t.Context())
	if err != nil || len(open) != 0 {
		t.Errorf("open = %v, %v", open, err)
	}
	var resolved bool
	if err := r.pool.QueryRow(t.Context(), `SELECT resolved_at IS NOT NULL FROM reconciliation_items
		WHERE rule = 'settlement_entry' AND subject_id = 'o'`).Scan(&resolved); err != nil || !resolved {
		t.Errorf("resolved = %t, %v", resolved, err)
	}
	r.reports(r.run(), nil)
}

func TestOnlyTheNamedItemsAreSettled(t *testing.T) {
	r := newWalletRig(t)
	first, second := r.twoUndos("o", "s", 10000, 10000)
	r.twice()

	got := r.correct(r.lineAsked("s", 10000, "undo:return:o1"))

	if !slices.Equal(got.Settled, []store.ReconciliationSubject{settling(first)}) {
		t.Errorf("settled = %v", got.Settled)
	}
	r.reports(r.run(), []job.Subject{second})
}

func TestFurtherItemsAreSettledByName(t *testing.T) {
	r := newWalletRig(t)
	first, second := r.twoUndos("o", "s", 500, 0)
	r.shift("sale:o", books.Commission, books.Seller, 1000)
	r.exec(`UPDATE payment_undos SET state = 'refused', code = 'invalid_undo' WHERE undo_id = 'return:o2'`)
	r.sell("other", "s", simple(1000))
	r.shift("sale:other", books.Commission, books.Seller, 1)
	r.twice()
	o := r.book.byID["o"]
	r.booked(o, returnOf("return:o3", 100000))
	r.shift("undo:return:o3", books.Seller, books.BuyerMoney, 100)
	r.run()

	sale := settlementOf("o")
	for _, refusal := range []struct {
		also job.Subject
		want error
	}{
		{settlementOf("other"), store.ErrAdjustmentTarget},
		{batchOf("o", "return:o3"), store.ErrAdjustmentTarget},
		{second, store.ErrAdjustmentBookingMissing},
	} {
		r.refused(r.itemAsked("s", -500, sale, refusal.also), refusal.want)
	}
	got := r.correct(r.itemAsked("s", -500, sale, first))
	if !slices.Equal(got.Settled, []store.ReconciliationSubject{settling(sale), settling(first)}) {
		t.Errorf("settled = %v", got.Settled)
	}
	found := r.run()
	for _, d := range found {
		if d.Subject == sale || d.Subject == first {
			t.Errorf("%v is reported again", d.Subject)
		}
	}
}

func (r *walletRig) compensatedUndo(order, seller string) (job.Subject, string, string) {
	r.t.Helper()
	o := r.sell(order, seller, planOrder)
	u := r.booked(o, goodwill.named("rpc:"+order).agora())
	back, ok := u.Compensation(21394)
	r.write(back, ok)
	return batchOf(order, "rpc:"+order), "undo:rpc:" + order, back.ID
}

func TestAnotherFaultIsReportedAgain(t *testing.T) {
	r := newWalletRig(t)
	item, undo, compensation := r.compensatedUndo("o", "s")
	r.shift(undo, books.Seller, books.BuyerMoney, 10000)
	r.twice()
	r.correct(r.itemAsked("s", 10000, item))
	r.reports(r.run(), nil)

	r.shift(compensation, books.Seller, books.Compensation, 500)

	d := difference(t, r.run(), item)
	if !strings.Contains(d.Ours, undo) || !strings.Contains(d.Ours, compensation) {
		t.Errorf("ours = %q, want both faults", d.Ours)
	}
}

func TestASubjectHasOneDifference(t *testing.T) {
	r := newWalletRig(t)
	item, undo, compensation := r.compensatedUndo("o", "s")
	r.shift(undo, books.Seller, books.BuyerMoney, 10000)
	r.shift(compensation, books.Seller, books.Compensation, 500)

	first := difference(t, r.find(job.Period{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)}), item)
	if !strings.Contains(first.Ours, "; ") || !strings.Contains(first.Theirs, "; ") {
		t.Errorf("texts = %q, %q, want both faults", first.Ours, first.Theirs)
	}
	for range 19 {
		if got := difference(t, r.find(job.Period{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)}), item); got != first {
			t.Fatalf("got %+v, then %+v", first, got)
		}
	}
}

func TestACorrectedOrderEndsAtZero(t *testing.T) {
	r := newWalletRig(t)
	whole := func(id string) job.Subject { return batchOf(id, "return:"+id) }
	for _, id := range []string{"right", "double", "taken"} {
		if id == "taken" {
			o := r.sell(id, id, simple(500000))
			r.booked(o, wholeReturn("return:"+id, 500000))
			r.correct(r.lineAsked(id, 1000, "sale:"+id))
			continue
		}
		r.oneDongLeft(id, id)
	}
	lost := r.sell("lost", "lost", simple(500000))
	p := wholeReturn("return:lost", 500000).agora()
	r.booked(lost, p)
	for _, id := range []string{"by-seller", "by-agora"} {
		o := r.sell(id, id, simple(500000))
		r.shift("sale:"+id, books.Seller, books.Commission, 1000)
		r.correct(r.lineAsked(id, 1000, "sale:"+id))
		part := wholeReturn("return:"+id, 500000)
		if id == "by-agora" {
			part = part.agora()
		}
		u := r.undo(o, part)
		batch, ok := u.Batch(26000)
		r.write(batch, ok)
		if id == "by-agora" {
			r.write(u.Compensation(474000))
		}
	}
	first := r.twice()
	night := difference(t, first, zeroOf("taken"))
	r.reports(first, []job.Subject{zeroOf("right"), zeroOf("double"), zeroOf("taken"), zeroOf("by-seller")}, reconcile.RuleOrderZero)
	r.proposes("by-seller", zeroOf("by-seller"), -1000)

	r.correct(r.itemAsked("right", -1, whole("right")))
	r.correct(r.itemAsked("double", -2, whole("double")))
	r.correct(r.itemAsked("lost", 475000, whole("lost")))
	taken := r.correct(r.itemAsked("taken", -1000, zeroOf("taken")))
	if len(taken.Settled) != 0 {
		t.Errorf("order_zero is stored as settled: %v", taken.Settled)
	}
	second := r.run()
	r.reports(second, []job.Subject{zeroOf("double"), zeroOf("by-seller")}, reconcile.RuleOrderZero)
	r.reports(second, nil, reconcile.RuleUndoBatch)
	if got := r.balance("lost"); got != 475000 {
		t.Errorf("lost has %d", got)
	}

	r.correct(r.lineAsked("taken", 1000, "adjustment:"+taken.ID))

	third := r.twice()
	if again := difference(t, third, zeroOf("taken")); again != night {
		t.Errorf("texts = %+v, want those of the first night %+v", again, night)
	}
	r.reports(third, []job.Subject{zeroOf("double"), zeroOf("taken"), zeroOf("by-seller")}, reconcile.RuleOrderZero)
	r.proposes("double", zeroOf("double"), 1)
}

func TestARefusedCorrectionSettlesNothing(t *testing.T) {
	r := newWalletRig(t)
	r.sell("o", "s", simple(500000))
	r.shift("sale:o", books.Commission, books.Seller, 1000)
	r.twice()
	ob, err := outbox.NewStore(r.pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	broken := store.NewPostgresCorrections(r.pool, store.NewSellerMoney(ob, store.SellerMoneyRows{
		Balance: func(store.BalanceChange) (outbox.Row, error) { return outbox.Row{}, errors.New("no row") },
	}))

	if _, err := broken.CreateAdjustment(t.Context(), r.itemAsked("s", -1000, settlementOf("o"))); err == nil {
		t.Fatal("want an error")
	}

	var settled int
	if err := r.pool.QueryRow(t.Context(), `SELECT count(*) FROM wallet_adjustment_items`).Scan(&settled); err != nil || settled != 0 {
		t.Errorf("settled %d, %v", settled, err)
	}
	r.reports(r.run(), []job.Subject{settlementOf("o")})
}

func TestEachRuleProposesItsAmount(t *testing.T) {
	r := newWalletRig(t)
	r.sell("high", "high", simple(500000))
	r.shift("sale:high", books.Commission, books.Seller, 1000)
	r.sell("theirs", "wrong", simple(500000)).SellerId = "theirs"
	lost := r.sell("lost", "lost", simple(500000))
	r.booked(lost, wholeReturn("return:lost", 500000).agora())
	item, undo, compensation := r.compensatedUndo("twice", "twice")
	r.shift(undo, books.Seller, books.BuyerMoney, 10000)
	r.shift(compensation, books.Seller, books.Compensation, 500)
	r.oneDongLeft("one", "one")
	r.exec(`INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, transfer_code, approved_at)
		VALUES ('short', 'short', 200000, 'VCB', '100001', 'A', $1, 'AGR000000000002', now())`, int32(store.PayoutStatusProcessing))
	r.write(books.PayoutBatch("short", "short", 180000), true)
	r.sell("swapped", "swapped", amounts{items: 1000, voucher: 100, voucherGoods: 100, xu: 400, money: 500})
	r.shift("sale:swapped", books.XuCost, books.VoucherCost, 300)

	r.twice()

	r.proposes("high", settlementOf("high"), -1000)
	r.proposes("theirs", settlementOf("theirs"), 475000)
	r.proposes("lost", batchOf("lost", "return:lost"), 475000)
	r.proposes("twice", item, 10500)
	r.proposes("one", zeroOf("one"), -1)
	r.proposes("one", batchOf("one", "return:one"), -1)
	r.proposes("short", subject(reconcile.RulePayoutEntry, "short"), -20000)
	r.proposes("swapped", settlementOf("swapped"), 0)
}

func (r *walletRig) sentPayout(id string, debit int64) {
	r.t.Helper()
	r.exec(`INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, transfer_code, approved_at)
		VALUES ($1::text, $1::text, 200000, 'VCB', '100001', 'A', $2, 'AGR' || upper(left(md5($1::text), 12)), now())`, id, int32(store.PayoutStatusProcessing))
	r.write(books.PayoutBatch(id, id, debit), true)
}

func (r *walletRig) failPayout(id string, unclaimed bool) {
	r.t.Helper()
	r.exec(`UPDATE payout_requests SET status = $2, failure = 'not_sent', unclaimed = $3, updated_at = now() WHERE id = $1`,
		id, int32(store.PayoutStatusFailed), unclaimed)
}

func TestAFailedPayoutProposesItsAmount(t *testing.T) {
	r := newWalletRig(t)
	r.sentPayout("no-way-back", 200000)
	r.failPayout("no-way-back", false)
	r.sentPayout("unclaimed", 200000)
	r.failPayout("unclaimed", true)
	r.sentPayout("small-debit", 180000)
	r.failPayout("small-debit", false)
	r.write(books.PayoutBackBatch("small-debit", "small-debit", 200000), true)
	r.sentPayout("corrected", 180000)
	r.correct(r.lineAsked("corrected", -20000, "payout:corrected"))
	r.failPayout("corrected", false)
	r.write(books.PayoutBackBatch("corrected", "corrected", 200000), true)

	payout := func(id string) job.Subject { return subject(reconcile.RulePayoutEntry, id) }
	r.reports(r.twice(), []job.Subject{payout("no-way-back"), payout("unclaimed"), payout("small-debit")}, reconcile.RulePayoutEntry)
	r.proposes("no-way-back", payout("no-way-back"), 200000)
	r.proposes("unclaimed", payout("unclaimed"), 0)
	r.proposes("small-debit", payout("small-debit"), -20000)
}

func TestASecondFaultProposesOnlyItself(t *testing.T) {
	r := newWalletRig(t)
	item, undo, compensation := r.compensatedUndo("o", "s")
	r.shift(undo, books.Seller, books.BuyerMoney, 10000)
	r.twice()
	first := r.correct(r.itemAsked("s", 10000, item))
	r.correct(r.lineAsked("s", -400, "adjustment:"+first.ID))
	r.reports(r.twice(), nil)

	r.shift(compensation, books.Seller, books.Compensation, 500)
	r.twice()

	r.proposes("s", item, 900)
}

func TestACorrectedPayoutMovesOn(t *testing.T) {
	r := newWalletRig(t)
	ids := []string{"failed", "paid"}
	items := make([]job.Subject, 0, len(ids))
	for _, id := range ids {
		r.payout(id, store.PayoutStatusProcessing)
		r.exec(`UPDATE payout_requests SET amount = 200000 WHERE id = $1`, id)
		r.shift("payout:"+id, books.Seller, books.Bank, 180000-10)
		items = append(items, subject(reconcile.RulePayoutEntry, id))
	}
	r.reports(r.twice(), slices.Clone(items), reconcile.RulePayoutEntry)
	for _, item := range items {
		r.proposes("s", item, -20000)
		r.correct(r.itemAsked("s", -20000, item))
	}
	r.reports(r.run(), nil, reconcile.RulePayoutEntry)

	r.exec(`UPDATE payout_requests SET status = 3, paid_at = now(), updated_at = now() WHERE id = 'paid'`)
	r.reports(r.run(), nil, reconcile.RulePayoutEntry)

	r.exec(`UPDATE payout_requests SET status = 20, failure = 'not_sent', updated_at = now() WHERE id = 'failed'`)
	r.write(books.PayoutBackBatch("failed", "s", 180000), true)
	r.reports(r.run(), items[:1], reconcile.RulePayoutEntry)
	r.reports(r.run(), items[:1], reconcile.RulePayoutEntry)
	r.proposes("s", items[0], 20000)
}
