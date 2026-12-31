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
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

const (
	RuleOrderPayment    = "order_payment"
	RulePaymentOrder    = "payment_order"
	RuleReturnRefund    = "return_refund"
	RuleSettlementEntry = "settlement_entry"
	RuleRefundEntry     = "refund_entry"
	RulePayoutEntry     = "payout_entry"
	RuleCodShare        = "cod_share"

	batch       = 200
	callTimeout = 10 * time.Second
)

// Rules are the rules of Money.
var Rules = []string{RuleOrderPayment, RulePaymentOrder, RuleReturnRefund, RuleSettlementEntry, RuleRefundEntry, RulePayoutEntry, RuleCodShare}

type Orders interface {
	ListOrderMoney(ctx context.Context, req *orderv1.ListOrderMoneyRequest, opts ...grpc.CallOption) (*orderv1.ListOrderMoneyResponse, error)
}

type check struct {
	orders Orders
	books  *store.ReconcileBooks
	found  []job.Difference
}

func Money(orders Orders, books *store.ReconcileBooks) job.Check {
	return func(ctx context.Context, p job.Period, open []job.Subject) ([]job.Difference, error) {
		c := &check{orders: orders, books: books}
		for _, step := range []func(context.Context, job.Period, []job.Subject) error{
			c.changedOrders, c.settledPayments, c.openItems, c.ownBooks,
		} {
			if err := step(ctx, p, open); err != nil {
				return nil, err
			}
		}
		return c.found, nil
	}
}

func (c *check) differ(rule, id, ours, theirs string) {
	c.found = append(c.found, job.Difference{Subject: job.Subject{Rule: rule, ID: id}, Ours: ours, Theirs: theirs})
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

func (c *check) openItems(ctx context.Context, _ job.Period, open []job.Subject) error {
	var orders, payments []string
	for _, s := range open {
		switch s.Rule {
		case RuleOrderPayment, RulePaymentOrder:
			orders = append(orders, s.ID)
		case RuleReturnRefund, RuleCodShare:
			order, _, _ := strings.Cut(s.ID, "/")
			orders = append(orders, order)
		case RuleSettlementEntry:
			payments = append(payments, s.ID)
		}
	}
	ofPayments, err := c.books.OrdersOfPayments(ctx, payments)
	if err != nil {
		return err
	}
	orders = append(orders, ofPayments...)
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
	refunds, err := c.books.RefundErrors(ctx, p.From, p.To, ids[RuleRefundEntry])
	if err != nil {
		return err
	}
	for _, e := range refunds {
		c.differ(RuleRefundEntry, e.ID, e.Ours, e.Theirs)
	}
	payouts, err := c.books.PayoutErrors(ctx, p.From, p.To, ids[RulePayoutEntry])
	if err != nil {
		return err
	}
	for _, e := range payouts {
		c.differ(RulePayoutEntry, e.ID, e.Ours, e.Theirs)
	}
	return nil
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
	var returns, valued []string
	known := make(map[string]bool, len(orders))
	for _, o := range orders {
		ids = append(ids, o.GetOrderId())
		known[o.GetOrderId()] = true
		for _, r := range o.GetRefundedReturns() {
			returns = append(returns, r.GetUndoId())
		}
		for _, r := range o.GetValuedReturns() {
			valued = append(valued, r.GetReturnId())
		}
	}
	payments, err := c.books.SettledPayments(ctx, ids)
	if err != nil {
		return err
	}
	refunds, err := c.books.StoredRefunds(ctx, returns)
	if err != nil {
		return err
	}
	sales, err := c.books.CashSales(ctx, ids)
	if err != nil {
		return err
	}
	reversals, err := c.books.CashReversals(ctx, valued)
	if err != nil {
		return err
	}
	for _, id := range asked {
		if p, ok := payments[id]; ok && !known[id] {
			c.differ(RulePaymentOrder, id, paymentText(p), "no order")
		}
	}
	for _, o := range orders {
		p, settled := payments[o.GetOrderId()]
		c.compareOrder(o, p, settled)
		c.compareCashSale(o, sales[o.GetOrderId()], reversals)
		for _, r := range o.GetRefundedReturns() {
			if !refunds[r.GetUndoId()] {
				_, id, _ := strings.Cut(r.GetUndoId(), ":")
				c.differ(RuleReturnRefund, o.GetOrderId()+"/"+id, "no refund", fmt.Sprintf("refunded with %d", r.GetRefundAmount()))
			}
		}
	}
	return nil
}

func (c *check) compareOrder(o *orderv1.OrderMoney, p store.SettledPayment, settled bool) {
	if !o.GetPaidOnline() && o.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_CANCELLED {
		if settled {
			c.differ(RulePaymentOrder, o.GetOrderId(), paymentText(p), orderText(o)+", not paid online")
		}
		return
	}
	switch o.GetStatus() {
	case orderv1.OrderStatus_ORDER_STATUS_PAID, orderv1.OrderStatus_ORDER_STATUS_SHIPPED, orderv1.OrderStatus_ORDER_STATUS_COMPLETED:
		if !settled {
			c.differ(RuleOrderPayment, o.GetOrderId(), "no settled payment", orderText(o))
			return
		}
		if p.Amount != o.GetTotalAmount() || p.XuAmount != o.GetXuAmount() {
			c.differ(RuleOrderPayment, o.GetOrderId(), paymentText(p), orderText(o))
		}
		c.compareSettlement(o, p)
	case orderv1.OrderStatus_ORDER_STATUS_CANCELLED:
		if settled && !p.FullyRefunded {
			c.differ(RulePaymentOrder, o.GetOrderId(), paymentText(p), orderText(o))
		}
	default:
		if settled {
			c.differ(RulePaymentOrder, o.GetOrderId(), paymentText(p), orderText(o))
		}
	}
}

func (c *check) compareSettlement(o *orderv1.OrderMoney, p store.SettledPayment) {
	if p.FullyRefunded && p.CreditSeller == "" {
		return
	}
	credit := p.Amount + p.XuAmount + o.GetPlatformDiscountAmount()
	commission := books.CommissionAmount(max(o.GetItemsSubtotal()-o.GetShopDiscountAmount(), 0), int64(p.RateBps))
	right := p.Credit == credit && (credit == 0 || p.CreditSeller == o.GetSellerId())
	if right && (p.Commission == 0 || p.Commission == commission) {
		return
	}
	c.differ(RuleSettlementEntry, p.ID,
		fmt.Sprintf("order %s: credit %d, commission %d", o.GetOrderId(), p.Credit, p.Commission),
		fmt.Sprintf("credit %d, commission %d at %d bps, seller of the order: %t", credit, commission, p.RateBps, p.CreditSeller == o.GetSellerId()))
}

// compareCashSale checks the platform share of an order that was not paid online.
func (c *check) compareCashSale(o *orderv1.OrderMoney, sale store.CashSale, reversals map[string]store.CashReversal) {
	var want store.CashSale
	if !o.GetPaidOnline() && o.GetStatus() == orderv1.OrderStatus_ORDER_STATUS_COMPLETED {
		want = store.CashSale{Cash: o.GetTotalAmount(), Xu: o.GetXuAmount(), Voucher: o.GetPlatformDiscountAmount()}
		want.Share = want.Xu + want.Voucher
		if want.Cash+want.Share > 0 {
			want.Stored, want.SellerID = true, o.GetSellerId()
		}
		if want.Share > 0 {
			want.ShareSeller = o.GetSellerId()
		}
	}
	if sale.OrderID = ""; sale != want {
		c.differ(RuleCodShare, o.GetOrderId(), cashText(sale), cashText(want)+", order "+strings.TrimPrefix(o.GetStatus().String(), "ORDER_STATUS_"))
	}
	for _, r := range o.GetValuedReturns() {
		share := r.GetXuAmount() + r.GetPlatformDiscountAmount()
		if share == 0 {
			continue
		}
		wantEntry := int64(0)
		if sale.ShareSeller != "" {
			wantEntry = -share
		}
		got, ok := reversals[r.GetReturnId()]
		if !ok || got.Xu != r.GetXuAmount() || got.Voucher != r.GetPlatformDiscountAmount() || got.Entry != wantEntry {
			c.differ(RuleCodShare, o.GetOrderId()+"/"+r.GetReturnId(),
				fmt.Sprintf("reversal of %d xu and %d voucher, entry %d", got.Xu, got.Voucher, got.Entry),
				fmt.Sprintf("return of %d xu and %d voucher, entry %d", r.GetXuAmount(), r.GetPlatformDiscountAmount(), wantEntry))
		}
	}
}

func cashText(s store.CashSale) string {
	return fmt.Sprintf("sale stored: %t, %d cash, %d xu, %d voucher, share %d", s.Stored, s.Cash, s.Xu, s.Voucher, s.Share)
}

func paymentText(p store.SettledPayment) string {
	return fmt.Sprintf("payment %s of %d and %d xu, refunded %d and %d xu", p.ID, p.Amount, p.XuAmount, p.Refunded, p.RefundedXu)
}

func orderText(o *orderv1.OrderMoney) string {
	return fmt.Sprintf("order %s of %d and %d xu", strings.TrimPrefix(o.GetStatus().String(), "ORDER_STATUS_"), o.GetTotalAmount(), o.GetXuAmount())
}
