package rpc_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const statementOrder = "order-statement-1"

func getStatement(ctx context.Context, f settlementFixture, orderID string) (*paymentv1.GetOrderStatementResponse, error) {
	return f.h.GetOrderStatement(ctx, &paymentv1.GetOrderStatementRequest{OrderId: orderID})
}

func mustStatement(ctx context.Context, t *testing.T, f settlementFixture, orderID string) *paymentv1.GetOrderStatementResponse {
	t.Helper()
	got, err := getStatement(ctx, f, orderID)
	if err != nil {
		t.Fatalf("statement of %s: %v", orderID, err)
	}
	return got
}

func (f settlementFixture) book(t *testing.T, b books.Batch) {
	t.Helper()
	if _, err := f.st.ledger.Book(b); err != nil {
		t.Fatal(err)
	}
}

func lineTypes(res *paymentv1.GetOrderStatementResponse) []paymentv1.WalletTransactionType {
	var out []paymentv1.WalletTransactionType
	for _, e := range res.GetEntries() {
		out = append(out, e.GetEntryType())
	}
	return out
}

func faultyBatch(orderID, seller string) books.Batch {
	return books.Batch{
		ID: "faulty-batch", Kind: books.KindSale, SellerID: seller, OrderID: orderID, ReferenceID: "faulty",
		Lines: []books.Line{{Account: books.Seller, Amount: 5}, {Account: books.Fee, Amount: -5}},
	}
}

func TestTheSellerReadsTheStatement(t *testing.T) {
	f := newSettlementFixture(t)
	sale, _ := books.Sale{
		OrderID: statementOrder, SellerID: "seller-S", Money: 392000, Xu: 37000, Voucher: 50000,
		Commission: 22350, RateBps: 500,
	}.Batch()
	f.book(t, sale)
	f.book(t, books.Batch{
		ID: "undo:r", Kind: books.KindUndo, SellerID: "seller-S", OrderID: statementOrder, ReferenceID: "r",
		Lines: []books.Line{
			{Account: books.Seller, Amount: -88135},
			{Account: books.BuyerMoney, Amount: 75290},
			{Account: books.XuCost, Amount: 7106},
			{Account: books.VoucherCost, Amount: 10377},
			{Account: books.Commission, Amount: -4638},
		},
	})
	released := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	f.st.ledger.Release(statementOrder, "seller-S", released)

	got := mustStatement(userCtx("seller-S"), t, f, statementOrder)
	want := []paymentv1.WalletTransactionType{
		paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT,
		paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION,
		paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION,
		paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION_REVERSAL,
		paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK,
		paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_XU_CLAWBACK,
	}
	amounts := []int64{479000, -22350, -75290, 4638, -10377, -7106}
	if !slices.Equal(lineTypes(got), want) || len(got.GetTotals()) != len(want) {
		t.Fatalf("lines %v totals %v", got.GetEntries(), got.GetTotals())
	}
	for i, e := range got.GetEntries() {
		total := got.GetTotals()[i]
		if e.GetAmount() != amounts[i] || total.GetType() != want[i] || total.GetAmount() != amounts[i] ||
			e.GetOrderId() != statementOrder || e.GetSellerId() != "seller-S" || e.GetId() == "" || e.GetBatchId() == "" ||
			e.GetEntryStatus() != paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_COMPLETED || e.GetCreatedAt() == nil {
			t.Fatalf("line %d: %v total %v", i, e, total)
		}
	}
	if got.GetOrderId() != statementOrder || got.GetSellerId() != "seller-S" || got.GetNet() != 368515 || got.GetCommissionRateBps() != 500 ||
		got.GetXuCredited() != 37000 || !got.GetReleasedAt().AsTime().Equal(released) || got.GetCash() != nil || len(got.GetOtherSellerIds()) != 0 {
		t.Fatalf("statement %v", got)
	}

	if err := f.st.settlement.CreditCodShare(context.Background(), store.CodSale{OrderID: "cash", SellerID: "seller-S", Cash: 300000}); err != nil {
		t.Fatal(err)
	}
	cash := mustStatement(userCtx("seller-S"), t, f, "cash")
	if cash.GetCash().GetReceived() != 300000 || cash.GetCash().GetGivenBack() != 0 || len(cash.GetEntries()) != 0 || cash.GetReleasedAt() != nil {
		t.Fatalf("cash statement %v", cash)
	}
}

func TestWhoReadsAStatement(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, statementOrder)
	f.pay(t, "order-pending", 100000, store.PaymentStatusPending)
	f.pay(t, "order-void", 100000, store.PaymentStatusPending)
	if _, err := f.st.payments.CancelUnpaid(context.Background(), "order-void"); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		ctx   context.Context
		order string
		want  codes.Code
	}{
		"the seller":                  {userCtx("seller-S"), statementOrder, codes.OK},
		"staff with payment.view":     {staffCtx("payment.view"), statementOrder, codes.OK},
		"the buyer":                   {userCtx("buyer-S"), statementOrder, codes.NotFound},
		"another seller":              {userCtx("seller-X"), statementOrder, codes.NotFound},
		"staff with wallet.view":      {staffCtx("wallet.view"), statementOrder, codes.NotFound},
		"a service":                   {principalCtx("seller-S", auth.TypeService, "payment:write", "payment.view"), statementOrder, codes.NotFound},
		"a visitor":                   {principalCtx("anonymous", auth.TypeAnonymous), statementOrder, codes.Unauthenticated},
		"the seller without an order": {userCtx("seller-S"), "", codes.InvalidArgument},
		"a user without an id":        {userCtx(""), statementOrder, codes.Unauthenticated},
		"no principal":                {context.Background(), statementOrder, codes.Unauthenticated},
		"the seller, order not paid":  {userCtx("seller-S"), "order-pending", codes.NotFound},
		"the seller, order voided":    {userCtx("seller-S"), "order-void", codes.NotFound},
	} {
		got, err := getStatement(tc.ctx, f, tc.order)
		if status.Code(err) != tc.want || (got != nil) != (tc.want == codes.OK) {
			t.Errorf("%s: %v %v, want %v", name, got, err, tc.want)
		}
		if tc.want == codes.NotFound && status.Convert(err).Message() != "statement not found" {
			t.Errorf("%s: message %q", name, status.Convert(err).Message())
		}
	}
}

func TestAStrangerCannotTellAnOrderFromNone(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, statementOrder)
	f.pay(t, "not-credited", 1000, store.PaymentStatusPaid)
	f.book(t, faultyBatch("faulty", "seller-S"))
	_, unknown := getStatement(userCtx("seller-X"), f, "unknown")
	if status.Code(unknown) != codes.NotFound || status.Convert(unknown).Message() != "statement not found" {
		t.Fatalf("unknown: %v", unknown)
	}
	for _, order := range []string{statementOrder, "not-credited", "faulty"} {
		_, err := getStatement(userCtx("seller-X"), f, order)
		if status.Code(err) != codes.NotFound || status.Convert(err).Message() != status.Convert(unknown).Message() {
			t.Errorf("%s: %v, want %v", order, err, unknown)
		}
	}
}

func TestAFaultyStatementSaysNothingOfTheOrder(t *testing.T) {
	st := newStores()
	var log bytes.Buffer
	f := settlementFixture{h: newHandlerLogged(t, st.service(t, nil), permissiveAudit, slog.New(slog.NewTextHandler(&log, nil))), st: st}
	f.book(t, faultyBatch(statementOrder, "seller-S"))
	got, err := getStatement(userCtx("seller-S"), f, statementOrder)
	if got != nil || status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal error" {
		t.Fatalf("%v %v", got, err)
	}
	for _, part := range []string{"faulty-batch", "fee"} {
		if !strings.Contains(log.String(), part) {
			t.Errorf("the log does not name %q: %s", part, log.String())
		}
	}
}

func TestTwoSellersOfOneOrderReadTheirOwnStatements(t *testing.T) {
	f := newSettlementFixture(t)
	f.credit(t, books.Sale{OrderID: statementOrder, SellerID: "seller-A", Money: 500000, Commission: 25000, RateBps: 500})
	f.st.ledger.Release(statementOrder, "seller-B", time.Now())
	staff := staffCtx("payment.view")
	check := func(netA, netB int64) {
		t.Helper()
		a := mustStatement(userCtx("seller-A"), t, f, statementOrder)
		b := mustStatement(userCtx("seller-B"), t, f, statementOrder)
		seen := mustStatement(staff, t, f, statementOrder)
		if a.GetSellerId() != "seller-A" || a.GetNet() != netA || b.GetSellerId() != "seller-B" || b.GetNet() != netB ||
			seen.GetSellerId() != "seller-B" || seen.GetNet() != netB || !slices.Equal(seen.GetOtherSellerIds(), []string{"seller-A"}) ||
			len(a.GetOtherSellerIds()) != 0 || len(b.GetOtherSellerIds()) != 0 {
			t.Fatalf("a %v, b %v, staff %v", a, b, seen)
		}
	}
	check(475000, 0)
	f.book(t, books.CorrectionBatch(books.KindAdjustment, "to-b", "seller-B", statementOrder, 475000))
	f.book(t, books.CorrectionBatch(books.KindAdjustment, "from-a", "seller-A", statementOrder, -475000))
	check(0, 475000)
	a := mustStatement(userCtx("seller-A"), t, f, statementOrder)
	if len(a.GetEntries()) != 3 || len(mustStatement(userCtx("seller-B"), t, f, statementOrder).GetEntries()) != 1 {
		t.Fatalf("a %v", a)
	}
}

func TestARefusedUndoOfAnotherSellerOpensNothing(t *testing.T) {
	f := newSettlementFixture(t)
	tx := f.pay(t, statementOrder, 310000, store.PaymentStatusPaid)
	f.credit(t, commissionedSale(statementOrder))
	in := storetest.Undo(tx, "return:r", 1000, "seller-B", 0)
	in.Invalid = true
	answer, err := f.st.settlement.BookUndo(context.Background(), in)
	if err != nil || answer.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED {
		t.Fatalf("%+v %v", answer, err)
	}
	if a := mustStatement(userCtx("seller-S"), t, f, statementOrder); len(a.GetEntries()) != 2 || a.GetNet() != 296000 {
		t.Fatalf("a %v", a)
	}
	b := mustStatement(userCtx("seller-B"), t, f, statementOrder)
	if b.GetSellerId() != "seller-B" || len(b.GetEntries()) != 0 || b.GetNet() != 0 || len(b.GetOtherSellerIds()) != 0 ||
		strings.Contains(b.String(), "seller-S") {
		t.Fatalf("b %v", b)
	}
}
