// Package reconcile compares the books of payment with the orders. The rules
// are the table of the spec money-reconciliation.
package reconcile

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

const (
	RuleOrderPayment    = "order_payment"
	RulePaymentOrder    = "payment_order"
	RuleSettlementEntry = "settlement_entry"
	RuleCodShare        = "cod_share"
	RuleUndoBooking     = "undo_booking"
	RuleUndoTransfer    = "undo_transfer"
	RuleUndoBatch       = "undo_batch"
	RuleOrderZero       = "order_zero"
	RuleLedgerBatch     = "ledger_batch"
	RuleReleasedOrder   = "released_order"
	RulePayoutEntry     = "payout_entry"
	RuleAdjustmentEntry = "adjustment_entry"
	RuleSellerDebt      = "seller_debt"
	RuleErasedWallet    = "erased_wallet"
	RuleCashDebt        = "cash_debt"

	batch       = 200
	callTimeout = 10 * time.Second
)

// Rules are the rules of Money. The subject of a rule about an undo is "<order id>/<undo id>".
var Rules = []string{
	RuleOrderPayment, RulePaymentOrder, RuleSettlementEntry, RuleCodShare, RuleUndoBooking, RuleUndoTransfer,
	RuleUndoBatch, RuleOrderZero, RuleLedgerBatch, RuleReleasedOrder, RulePayoutEntry,
	RuleAdjustmentEntry, RuleSellerDebt, RuleErasedWallet,
	RuleCashDebt,
}

type Orders interface {
	ListOrderMoney(ctx context.Context, req *orderv1.ListOrderMoneyRequest, opts ...grpc.CallOption) (*orderv1.ListOrderMoneyResponse, error)
}

type check struct {
	orders  Orders
	books   *store.ReconcileBooks
	found   []job.Difference
	amounts map[job.Subject]store.ItemAmount
	missing map[job.Subject]bool
}

func Money(orders Orders, books *store.ReconcileBooks) job.Check {
	return func(ctx context.Context, p job.Period, open []job.Subject) ([]job.Difference, error) {
		startedAt, err := books.Now(ctx)
		if err != nil {
			return nil, err
		}
		c := &check{orders: orders, books: books, amounts: map[job.Subject]store.ItemAmount{}, missing: map[job.Subject]bool{}}
		for _, step := range []func(context.Context, job.Period, []job.Subject) error{
			c.changedOrders, c.settledPayments, c.undoneOrders, c.correctedOrders, c.openDebts, c.openItems, c.ownBooks,
		} {
			if err := step(ctx, p, open); err != nil {
				return nil, err
			}
		}
		return c.settle(ctx, startedAt)
	}
}

func (c *check) differ(rule, id, ours, theirs string) {
	c.found = append(c.found, job.Difference{Subject: job.Subject{Rule: rule, ID: id}, Ours: ours, Theirs: theirs})
}

func (c *check) lacks(rule, id, sellerID, orderID string, amount int64) {
	c.amounts[job.Subject{Rule: rule, ID: id}] = store.ItemAmount{SellerID: sellerID, OrderID: orderID, Amount: amount}
}

// sellerEntry is what the batch has in the wallet of the seller.
func sellerEntry(b books.Batch, sellerID string) int64 {
	if b.SellerID != sellerID {
		return 0
	}
	return lineOf(b, books.Seller)
}

func (c *check) call(ctx context.Context, req *orderv1.ListOrderMoneyRequest) (*orderv1.ListOrderMoneyResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	resp, err := c.orders.ListOrderMoney(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("read the money of orders: %w", err)
	}
	return resp, nil
}

func (c *check) changedOrders(ctx context.Context, p job.Period, _ []job.Subject) error {
	req := &orderv1.ListOrderMoneyRequest{UpdatedFrom: timestamppb.New(p.From), UpdatedTo: timestamppb.New(p.To)}
	for {
		resp, err := c.call(ctx, req)
		if err != nil {
			return err
		}
		if err := c.compare(ctx, resp.GetOrders(), nil); err != nil {
			return err
		}
		if resp.GetNextCursor() == "" {
			return nil
		}
		req.Cursor = resp.GetNextCursor()
	}
}

func (c *check) settledPayments(ctx context.Context, p job.Period, _ []job.Subject) error {
	var after store.SettledPosition
	for {
		page, err := c.books.SettledUpdated(ctx, p.From, p.To, after, batch)
		if err != nil || len(page) == 0 {
			return err
		}
		ids := make([]string, len(page))
		for i, s := range page {
			ids[i] = s.OrderID
		}
		if err := c.compareByID(ctx, ids); err != nil {
			return err
		}
		if len(page) < batch {
			return nil
		}
		after = page[len(page)-1]
	}
}

func (c *check) undoneOrders(ctx context.Context, p job.Period, _ []job.Subject) error {
	after := ""
	for {
		ids, err := c.books.UndoneOrders(ctx, p.From, p.To, after, batch)
		if err != nil || len(ids) == 0 {
			return err
		}
		if err := c.compareByID(ctx, ids); err != nil {
			return err
		}
		if len(ids) < batch {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

func (c *check) correctedOrders(ctx context.Context, p job.Period, _ []job.Subject) error {
	after := ""
	for {
		ids, err := c.books.CorrectedOrders(ctx, p.From, p.To, after, batch)
		if err != nil || len(ids) == 0 {
			return err
		}
		if err := c.compareByID(ctx, ids); err != nil {
			return err
		}
		if len(ids) < batch {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

func (c *check) openItems(ctx context.Context, _ job.Period, open []job.Subject) error {
	var orders []string
	for _, s := range open {
		switch s.Rule {
		case RuleOrderPayment, RulePaymentOrder, RuleSettlementEntry, RuleCodShare, RuleOrderZero, RuleReleasedOrder,
			RuleUndoBooking, RuleUndoTransfer, RuleUndoBatch, RuleCashDebt:
			order, _, _ := strings.Cut(s.ID, "/")
			orders = append(orders, order)
		}
	}
	slices.Sort(orders)
	for chunk := range slices.Chunk(slices.Compact(orders), batch) {
		if err := c.compareByID(ctx, chunk); err != nil {
			return err
		}
	}
	return nil
}

func (c *check) ownBooks(ctx context.Context, p job.Period, open []job.Subject) error {
	ids := map[string][]string{}
	for _, s := range open {
		ids[s.Rule] = append(ids[s.Rule], s.ID)
	}
	for _, own := range []struct {
		rule string
		read func(context.Context, time.Time, time.Time, []string) ([]store.BookError, error)
	}{
		{RuleLedgerBatch, c.books.BatchErrors},
		{RulePayoutEntry, c.books.PayoutErrors},
		{RuleAdjustmentEntry, c.books.AdjustmentErrors},
		{RuleSellerDebt, c.books.DebtErrors},
		{RuleErasedWallet, c.books.ErasedWalletErrors},
	} {
		found, err := own.read(ctx, p.From, p.To, ids[own.rule])
		if err != nil {
			return err
		}
		for _, e := range found {
			c.differ(own.rule, e.ID, e.Ours, e.Theirs)
		}
	}
	return nil
}

// settle gives each subject one difference, stores what each wallet lacks and leaves out what a correction settled.
func (c *check) settle(ctx context.Context, startedAt time.Time) ([]job.Difference, error) {
	found := joined(c.found)
	if err := c.payoutAmounts(ctx, found); err != nil {
		return nil, err
	}
	var rules, ids []string
	for _, d := range found {
		if d.Rule != RuleOrderZero {
			rules, ids = append(rules, d.Rule), append(ids, d.ID)
		}
	}
	items, err := c.books.SettledItems(ctx, rules, ids)
	if err != nil {
		return nil, err
	}
	of := map[job.Subject][]store.SettledItem{}
	for _, it := range items {
		s := job.Subject{Rule: it.Rule, ID: it.SubjectID}
		of[s] = append(of[s], it)
	}
	var open []job.Difference
	var amounts []store.ItemAmount
	var settled []store.SettledItem
	for _, d := range found {
		corrections := of[d.Subject]
		if slices.ContainsFunc(corrections, func(s store.SettledItem) bool {
			return s.Stored && s.Ours == d.Ours && s.Theirs == d.Theirs
		}) {
			continue
		}
		amount, ok := c.amounts[d.Subject]
		if !ok {
			open = append(open, d)
			continue
		}
		var corrected int64
		var named *store.SettledItem
		stored := false
		for _, s := range corrections {
			if s.SellerID != amount.SellerID {
				continue
			}
			corrected += s.Amount
			if s.Stored {
				stored = true
			} else {
				named = &s
			}
		}
		if d.Rule != RuleOrderZero {
			lacked := amount.Amount
			amount.Amount -= corrected
			if lacked != 0 && amount.Amount == 0 && named != nil && !stored && !c.missing[d.Subject] {
				named.Ours, named.Theirs = d.Ours, d.Theirs
				settled = append(settled, *named)
				continue
			}
		}
		amount.Rule, amount.SubjectID, amount.Ours, amount.Theirs = d.Rule, d.ID, d.Ours, d.Theirs
		amounts = append(amounts, amount)
		open = append(open, d)
	}
	if err := c.books.SaveAmounts(ctx, startedAt, amounts, settled); err != nil {
		return nil, err
	}
	return open, nil
}

func (c *check) payoutAmounts(ctx context.Context, found []job.Difference) error {
	var ids []string
	for _, d := range found {
		if d.Rule == RulePayoutEntry {
			ids = append(ids, d.ID)
		}
	}
	amounts, err := c.books.PayoutAmounts(ctx, ids)
	if err != nil {
		return err
	}
	for _, a := range amounts {
		c.amounts[job.Subject{Rule: RulePayoutEntry, ID: a.SubjectID}] = a
	}
	return nil
}

func joined(found []job.Difference) []job.Difference {
	var subjects []job.Subject
	texts := map[job.Subject][][2]string{}
	for _, d := range found {
		if texts[d.Subject] == nil {
			subjects = append(subjects, d.Subject)
		}
		texts[d.Subject] = append(texts[d.Subject], [2]string{d.Ours, d.Theirs})
	}
	out := make([]job.Difference, len(subjects))
	for i, s := range subjects {
		pairs := texts[s]
		slices.SortFunc(pairs, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
		pairs = slices.Compact(pairs)
		ours, theirs := make([]string, len(pairs)), make([]string, len(pairs))
		for j, p := range pairs {
			ours[j], theirs[j] = p[0], p[1]
		}
		out[i] = job.Difference{Subject: s, Ours: strings.Join(ours, "; "), Theirs: strings.Join(theirs, "; ")}
	}
	return out
}

func (c *check) compareByID(ctx context.Context, orderIDs []string) error {
	resp, err := c.call(ctx, &orderv1.ListOrderMoneyRequest{OrderIds: orderIDs})
	if err != nil {
		return err
	}
	return c.compare(ctx, resp.GetOrders(), orderIDs)
}

// compare applies the rules across the services to orders. asked names the
// orders that were looked up by id: one that is missing in orders is unknown.
func (c *check) compare(ctx context.Context, orders []*orderv1.OrderMoney, asked []string) error {
	ids := slices.Clone(asked)
	known := make(map[string]bool, len(orders))
	for _, o := range orders {
		ids = append(ids, o.GetOrderId())
		known[o.GetOrderId()] = true
	}
	stored, err := c.books.OfOrders(ctx, ids)
	if err != nil {
		return err
	}
	for _, id := range asked {
		if known[id] {
			continue
		}
		if p, ok := stored.Payments[id]; ok {
			c.differ(RulePaymentOrder, id, paymentText(p), "no order")
		}
		for _, u := range stored.Undos[id] {
			c.differ(RuleUndoBooking, undoSubject(u), undoText(u), "no order")
			if u.CashDebt > 0 {
				c.differ(RuleCashDebt, undoSubject(u), debtText(u.CashDebt), "no order")
			}
		}
		if stored.Released[id] {
			c.differ(RuleReleasedOrder, id, "released", "no order")
		}
	}
	for _, o := range orders {
		c.compareOrder(newOrderView(o, stored))
	}
	return nil
}

type orderView struct {
	order    *orderv1.OrderMoney
	payment  store.SettledPayment
	settled  bool
	cash     store.CashSale
	cashSold bool
	undos    []store.ReconciledUndo
	listed   map[string]*orderv1.UndoMoney
	batches  map[string]books.Batch
	released bool
}

func newOrderView(o *orderv1.OrderMoney, stored store.OrderBooks) orderView {
	id := o.GetOrderId()
	v := orderView{order: o, undos: stored.Undos[id], released: stored.Released[id]}
	v.payment, v.settled = stored.Payments[id]
	v.cash, v.cashSold = stored.CashSales[id]
	v.listed = make(map[string]*orderv1.UndoMoney, len(o.GetUndos()))
	for _, u := range o.GetUndos() {
		v.listed[u.GetUndoId()] = u
	}
	v.batches = make(map[string]books.Batch, len(stored.Batches[id]))
	for _, b := range stored.Batches[id] {
		v.batches[b.ID] = b
	}
	return v
}

func (v orderView) sale(kind books.Kind) (books.Batch, bool) {
	b, ok := v.batches["sale:"+v.order.GetOrderId()]
	return b, ok && b.Kind == kind
}

// credited says whether the sale of the order was booked. A cash sale without xu and voucher has no batch.
func (v orderView) credited() bool {
	if !v.order.GetPaidOnline() {
		return v.cashSold
	}
	_, ok := v.sale(books.KindSale)
	return ok
}

func (c *check) compareOrder(v orderView) {
	c.comparePayment(v)
	c.compareSettlement(v)
	c.compareCashSale(v)
	c.compareBookings(v)
	c.compareTransfers(v)
	c.compareUndoBatches(v)
	c.compareCashDebts(v)
	c.compareZero(v)
	o := v.order
	if closed := o.GetReturnsClosedAt() != nil; closed != v.released {
		c.differ(RuleReleasedOrder, o.GetOrderId(), fmt.Sprintf("released: %t", v.released), fmt.Sprintf("release written: %t", closed))
	}
}

func (c *check) comparePayment(v orderView) {
	o, p := v.order, v.payment
	if !o.GetPaidOnline() && o.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_CANCELLED {
		if v.settled {
			c.differ(RulePaymentOrder, o.GetOrderId(), paymentText(p), orderText(o)+", not paid online")
		}
		return
	}
	switch o.GetStatus() {
	case orderv1.OrderStatus_ORDER_STATUS_PAID, orderv1.OrderStatus_ORDER_STATUS_SHIPPED, orderv1.OrderStatus_ORDER_STATUS_COMPLETED:
		if !v.settled {
			c.differ(RuleOrderPayment, o.GetOrderId(), "no settled payment", orderText(o))
			return
		}
		if p.Amount != o.GetTotalAmount() || p.XuAmount != o.GetXuAmount() {
			c.differ(RuleOrderPayment, o.GetOrderId(), paymentText(p), orderText(o))
		}
	case orderv1.OrderStatus_ORDER_STATUS_CANCELLED:
		if v.settled && p.Status != store.PaymentStatusRefunded && allBooked(o) {
			c.differ(RulePaymentOrder, o.GetOrderId(), paymentText(p), orderText(o))
		}
	default:
		if v.settled {
			c.differ(RulePaymentOrder, o.GetOrderId(), paymentText(p), orderText(o))
		}
	}
}

func allBooked(o *orderv1.OrderMoney) bool {
	return !slices.ContainsFunc(o.GetUndos(), func(u *orderv1.UndoMoney) bool {
		return u.GetBookingState() != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
	})
}

func (c *check) compareSettlement(v orderView) {
	o := v.order
	cancelled := o.GetStatus() == orderv1.OrderStatus_ORDER_STATUS_CANCELLED
	if !v.settled || (!o.GetPaidOnline() && !cancelled) || o.GetStatus() == orderv1.OrderStatus_ORDER_STATUS_PENDING {
		return
	}
	got, ok := v.batches["sale:"+o.GetOrderId()]
	if !ok && cancelled {
		return
	}
	want, wanted := v.wantedSale(got.RateBps)
	if ok == wanted && (!ok || (got.Kind == want.Kind && got.SameContent(want))) {
		return
	}
	seller := o.GetSellerId()
	c.differ(RuleSettlementEntry, o.GetOrderId(), batchText(got, ok, seller),
		batchText(want, wanted, seller)+fmt.Sprintf(" at %d bps", got.RateBps))
	c.lacks(RuleSettlementEntry, o.GetOrderId(), seller, o.GetOrderId(), sellerEntry(want, seller)-sellerEntry(got, seller))
	c.missing[job.Subject{Rule: RuleSettlementEntry, ID: o.GetOrderId()}] = !ok
}

func (v orderView) wantedSale(rateBps int32) (books.Batch, bool) {
	o := v.order
	return books.Sale{
		OrderID: o.GetOrderId(), SellerID: o.GetSellerId(), Money: v.payment.Amount, Xu: v.payment.XuAmount,
		Voucher:    o.GetPlatformDiscountAmount(),
		Commission: books.CommissionAmount(max(o.GetItemsSubtotal()-o.GetShopDiscountAmount(), 0), int64(rateBps)),
	}.Batch()
}

// compareCashSale checks the platform share of an order that was not paid online.
func (c *check) compareCashSale(v orderView) {
	o := v.order
	var want store.CashSale
	var wantBatch books.Batch
	var stored, booked bool
	if !o.GetPaidOnline() && o.GetStatus() == orderv1.OrderStatus_ORDER_STATUS_COMPLETED {
		want = store.CashSale{
			OrderID: o.GetOrderId(), SellerID: o.GetSellerId(), Cash: o.GetTotalAmount(), Xu: o.GetXuAmount(), Voucher: o.GetPlatformDiscountAmount(),
		}
		stored = want.Cash+want.Xu+want.Voucher > 0
		wantBatch, booked = books.Sale{
			OrderID: o.GetOrderId(), SellerID: o.GetSellerId(), Xu: want.Xu, Voucher: want.Voucher, Cash: true,
		}.Batch()
	}
	if !stored {
		want = store.CashSale{}
	}
	got, ok := v.sale(books.KindCodSale)
	if v.cashSold == stored && v.cash == want && ok == booked && (!ok || got.SameContent(wantBatch)) {
		return
	}
	seller := o.GetSellerId()
	c.differ(RuleCodShare, o.GetOrderId(), cashText(v.cashSold, v.cash)+", "+batchText(got, ok, seller),
		cashText(stored, want)+", "+batchText(wantBatch, booked, seller)+", order "+statusText(o))
	c.lacks(RuleCodShare, o.GetOrderId(), seller, o.GetOrderId(), sellerEntry(wantBatch, seller)-sellerEntry(got, seller))
	c.missing[job.Subject{Rule: RuleCodShare, ID: o.GetOrderId()}] = !v.cashSold
}

type undoParts struct {
	seq                                                       int32
	kind                                                      orderv1.UndoKind
	channel                                                   orderv1.UndoChannel
	bearer                                                    orderv1.UndoBearer
	before, goods, shipping, money, xu, voucher, voucherGoods int64
	allGoods                                                  bool
}

func (c *check) compareBookings(v orderView) {
	o := v.order
	booked := make(map[string]store.ReconciledUndo, len(v.undos))
	for _, u := range v.undos {
		booked[u.ID] = u
		if _, ok := v.listed[u.ID]; !ok {
			c.differ(RuleUndoBooking, undoSubject(u), undoText(u), "order has no such undo")
		}
	}
	listed := slices.SortedFunc(slices.Values(o.GetUndos()), func(a, b *orderv1.UndoMoney) int { return int(a.GetSeq() - b.GetSeq()) })
	var before int64
	for _, u := range listed {
		subject := o.GetOrderId() + "/" + u.GetUndoId()
		theirs := partsOfOrder(u)
		row, ok := booked[u.GetUndoId()]
		switch {
		case !ok:
			c.differ(RuleUndoBooking, subject, "no booking", fmt.Sprintf("%+v", theirs))
		case row.State != store.UndoBooked:
			c.differ(RuleUndoBooking, subject, row.State+" "+row.Code, fmt.Sprintf("%+v", theirs))
		case partsOfRow(row) != theirs:
			c.differ(RuleUndoBooking, subject, fmt.Sprintf("%+v", partsOfRow(row)), fmt.Sprintf("%+v", theirs))
		case u.GetBookingState() != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED || u.GetAnswerVersion() != row.Version:
			c.differ(RuleUndoBooking, subject, fmt.Sprintf("booked, version %d", row.Version),
				fmt.Sprintf("%s, version %d", u.GetBookingState(), u.GetAnswerVersion()))
		}
		if u.GetBeforeValue() != before {
			c.differ(RuleUndoBooking, subject, fmt.Sprintf("undos before it: %d", before), fmt.Sprintf("value before it: %d", u.GetBeforeValue()))
		}
		before += u.GetMoney() + u.GetXu()
	}
	c.compareRefunded(v)
}

func (c *check) compareRefunded(v orderView) {
	if !v.settled {
		return
	}
	p := v.payment
	var money, xu int64
	subject := p.OrderID
	for _, u := range v.undos {
		if u.State == store.UndoBooked && u.PaymentID == p.ID {
			money, xu, subject = money+u.Money, xu+u.Xu, undoSubject(u)
		}
	}
	if money != p.Refunded || xu != p.RefundedXu {
		c.differ(RuleUndoBooking, subject, paymentText(p), fmt.Sprintf("undos of %d and %d xu", money, xu))
	}
}

func partsOfOrder(u *orderv1.UndoMoney) undoParts {
	return undoParts{
		u.GetSeq(), u.GetKind(), u.GetChannel(), u.GetBorneBy(), u.GetBeforeValue(), u.GetGoodsValue(), u.GetShippingValue(),
		u.GetMoney(), u.GetXu(), u.GetPlatformVoucher(), u.GetPlatformVoucherGoods(), u.GetAllGoodsUndone(),
	}
}

func partsOfRow(u store.ReconciledUndo) undoParts {
	return undoParts{
		u.Seq, u.Kind, u.Channel, u.BorneBy, u.Before, u.Goods, u.Shipping, u.Money, u.Xu, u.Voucher, u.VoucherGoods, u.AllGoodsUndone,
	}
}

func (c *check) compareTransfers(v orderView) {
	for _, u := range v.undos {
		if u.State != store.UndoBooked {
			continue
		}
		var sent int64
		switch u.Channel {
		case orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
			sent = u.Money
		case orderv1.UndoChannel_UNDO_CHANNEL_NONE:
			sent = u.LateMoney
		}
		var right bool
		switch {
		case sent > 0:
			right = u.Transfer != nil && u.Transfer.Amount == sent && u.TransferState == u.Transfer.State
		case u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH:
			right = u.Transfer == nil && u.TransferState == store.TransferStateNone
		default:
			right = u.Transfer == nil && (u.TransferState == store.TransferStateNothingToSend || u.TransferState == store.TransferStateNotCollected)
		}
		if right {
			continue
		}
		transfer := "no transfer"
		if u.Transfer != nil {
			transfer = fmt.Sprintf("transfer of %d, %s", u.Transfer.Amount, u.Transfer.State)
		}
		c.differ(RuleUndoTransfer, undoSubject(u), fmt.Sprintf("%d to send, %q", sent, u.TransferState), transfer)
	}
}

func isCompensation(k books.Kind) bool {
	return k == books.KindCompensation || k == books.KindCompensationCash
}

// ending returns the booked undo that ended the order, if any, and the booked goodwill refunds.
func (v orderView) ending() (*store.ReconciledUndo, map[string]bool) {
	var ender *store.ReconciledUndo
	goodwill := map[string]bool{}
	for _, u := range v.undos {
		if u.State != store.UndoBooked {
			continue
		}
		if ender == nil && u.EndsOrder() {
			ender = &u
		}
		if u.Kind == orderv1.UndoKind_UNDO_KIND_GOODWILL {
			goodwill[u.ID] = true
		}
	}
	return ender, goodwill
}

func (c *check) compareUndoBatches(v orderView) {
	var commission int64
	if sale, ok := v.sale(books.KindSale); ok {
		commission = lineOf(sale, books.Commission)
	}
	ender, goodwill := v.ending()
	seller := v.order.GetSellerId()
	lacking := map[string]int64{}
	booked := map[string]bool{}
	differ := func(undoID, ours, theirs string, amount int64) {
		subject := v.order.GetOrderId() + "/" + undoID
		c.differ(RuleUndoBatch, subject, ours, theirs)
		lacking[subject] += amount
		c.lacks(RuleUndoBatch, subject, seller, v.order.GetOrderId(), lacking[subject])
		c.missing[job.Subject{Rule: RuleUndoBatch, ID: subject}] = !booked[undoID]
	}
	for _, u := range v.undos {
		booked[u.ID] = u.State == store.UndoBooked
	}
	credited := v.credited()
	for _, u := range v.undos {
		together := ender != nil && goodwill[u.ID]
		var want []books.Batch
		if u.State == store.UndoBooked {
			want = v.batchesOf(u, commission, credited, together)
		}
		wanted := map[string]bool{}
		for _, w := range want {
			wanted[w.ID] = true
			if got, ok := v.batches[w.ID]; !ok || got.Kind != w.Kind || !got.SameContent(w) {
				differ(u.ID, batchText(got, ok, seller), batchText(w, true, seller), sellerEntry(w, seller)-sellerEntry(got, seller))
			}
		}
		for _, got := range v.batches {
			if got.ReferenceID != u.ID || wanted[got.ID] || got.Kind == books.KindCompensationBack || (together && isCompensation(got.Kind)) {
				continue
			}
			differ(u.ID, batchText(got, true, seller), "no such batch", -sellerEntry(got, seller))
		}
	}
	var sum int64
	for _, b := range v.batches {
		switch {
		case b.Kind == books.KindCompensationBack && ender == nil:
			differ(b.ReferenceID, batchText(b, true, seller), "no undo ended the order", -sellerEntry(b, seller))
		case b.Kind == books.KindCompensationBack || (isCompensation(b.Kind) && goodwill[b.ReferenceID]):
			sum += lineOf(b, books.Compensation)
		}
	}
	if ender != nil && sum != 0 {
		differ(ender.ID, fmt.Sprintf("compensations of goodwill refunds that were not taken back: %d", -sum), "0", sum)
	}
}

// batchesOf returns the batches that a booked undo has on the order. together leaves out the compensations of a goodwill
// refund of an order that was ended, which are checked as a sum.
func (v orderView) batchesOf(u store.ReconciledUndo, commission int64, credited, together bool) []books.Batch {
	var want []books.Batch
	add := func(b books.Batch, ok bool) {
		if ok {
			want = append(want, b)
		}
	}
	main, hasMain := u.Batch(commission)
	if credited {
		add(main, hasMain)
	}
	if u.BorneBy != orderv1.UndoBearer_UNDO_BEARER_AGORA || together {
		return want
	}
	switch {
	case u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL && u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE:
		add(u.Compensation(u.Goods + u.VoucherGoods))
	case credited:
		add(u.Compensation(-lineOf(main, books.Seller)))
	}
	cashDone := v.listed[u.ID].GetMoneyState() == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH && credited && cashDone {
		add(u.CompensationCash())
	}
	return want
}

// compensated is what the booked undos say that Agora pays the seller and does not take back.
func (v orderView) compensated() int64 {
	var commission int64
	if sale, ok := v.sale(books.KindSale); ok {
		want, _ := v.wantedSale(sale.RateBps)
		commission = lineOf(want, books.Commission)
	}
	ender, goodwill := v.ending()
	var sum int64
	for _, u := range v.undos {
		if u.State != store.UndoBooked {
			continue
		}
		for _, b := range v.batchesOf(u, commission, v.credited(), ender != nil && goodwill[u.ID]) {
			if isCompensation(b.Kind) {
				sum += lineOf(b, books.Seller)
			}
		}
	}
	return sum
}

// compareZero holds the seller of an order whose goods are all undone to the shipping that was not undone, with the part
// of the platform voucher that paid it, and to what Agora compensates.
func (c *check) compareZero(v orderView) {
	o := v.order
	if !v.credited() {
		return
	}
	var goods, money, xu, voucher int64
	booked := false
	for _, u := range v.undos {
		if u.State == store.UndoBooked {
			booked, goods = true, goods+u.Goods+u.VoucherGoods
			money, xu, voucher = money+u.Money, xu+u.Xu, voucher+u.Voucher
		}
	}
	if !booked || goods != o.GetItemsSubtotal()-o.GetShopDiscountAmount() {
		return
	}
	moneyLeft, xuLeft := o.GetTotalAmount()-money, o.GetXuAmount()-xu
	voucherLeft := o.GetPlatformDiscountAmount() - voucher
	kept := moneyLeft + xuLeft + voucherLeft
	if !o.GetPaidOnline() {
		moneyLeft, kept = 0, xuLeft+voucherLeft
	}
	seller := o.GetSellerId()
	sums := map[books.Account]int64{}
	var own, others int64
	corrected := false
	for _, b := range v.batches {
		corrected = corrected || b.Kind == books.KindAdjustment
		own += sellerEntry(b, seller)
		if b.SellerID != seller {
			others += lineOf(b, books.Seller)
		}
		for _, l := range b.Lines {
			sums[l.Account] += l.Amount
		}
	}
	should := kept + v.compensated()
	var ours, theirs string
	if corrected {
		if own == should && others == 0 {
			return
		}
		ours = fmt.Sprintf("seller %d, another seller %d", own, others)
		theirs = fmt.Sprintf("seller %d, another seller 0", should)
	} else {
		want := map[books.Account]int64{
			books.Seller: kept - sums[books.Compensation], books.Commission: 0, books.BuyerMoney: -moneyLeft,
			books.XuCost: -xuLeft, books.VoucherCost: -voucherLeft,
		}
		wrong := false
		var has, wanted []string
		for _, account := range []books.Account{books.Seller, books.Commission, books.BuyerMoney, books.XuCost, books.VoucherCost} {
			wrong = wrong || sums[account] != want[account]
			has = append(has, fmt.Sprintf("%s %d", account, sums[account]))
			wanted = append(wanted, fmt.Sprintf("%s %d", account, want[account]))
		}
		if !wrong {
			return
		}
		ours, theirs = strings.Join(has, ", "), strings.Join(wanted, ", ")
	}
	c.differ(RuleOrderZero, o.GetOrderId(), "entries of the order: "+ours, theirs)
	c.lacks(RuleOrderZero, o.GetOrderId(), seller, o.GetOrderId(), should-own)
}

func lineOf(b books.Batch, account books.Account) int64 {
	for _, l := range b.Lines {
		if l.Account == account {
			return l.Amount
		}
	}
	return 0
}

func undoSubject(u store.ReconciledUndo) string { return u.OrderID + "/" + u.ID }

func undoText(u store.ReconciledUndo) string {
	return fmt.Sprintf("%s undo of %d and %d xu", u.State, u.Money, u.Xu)
}

func batchText(b books.Batch, ok bool, sellerID string) string {
	if !ok {
		return "no batch"
	}
	whose := ""
	if b.SellerID != sellerID {
		whose = " of another seller"
	}
	return fmt.Sprintf("batch %s of %s%s: %v", b.ID, b.Kind, whose, b.Lines)
}

func cashText(stored bool, s store.CashSale) string {
	return fmt.Sprintf("sale stored: %t, %d cash, %d xu, %d voucher", stored, s.Cash, s.Xu, s.Voucher)
}

func paymentText(p store.SettledPayment) string {
	return fmt.Sprintf("payment %s of %d and %d xu, refunded %d and %d xu", p.ID, p.Amount, p.XuAmount, p.Refunded, p.RefundedXu)
}

func statusText(o *orderv1.OrderMoney) string {
	return strings.TrimPrefix(o.GetStatus().String(), "ORDER_STATUS_")
}

func orderText(o *orderv1.OrderMoney) string {
	return fmt.Sprintf("order %s of %d and %d xu", statusText(o), o.GetTotalAmount(), o.GetXuAmount())
}
