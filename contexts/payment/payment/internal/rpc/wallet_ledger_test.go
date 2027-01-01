package rpc_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func setupLedgerHandler(t *testing.T) (*rpc.Handler, *fake.InMemoryLedgerRepository) {
	t.Helper()
	st := newStores()
	return newHandler(t, st.service(t, nil), permissiveAudit), st.ledger
}

func authCtx(id string) context.Context {
	return principalCtx(id, auth.TypeUser, "payment:read", "payment:write", "listing.write")
}

func TestPaymentHandler_WalletLedger(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	ctx := authCtx("seller-1")

	// Seed a sale in the books, then defaulting seller_id to the principal.
	if err := ledger.BookReleased("seller-1", 1000000); err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	// GetWalletBalance defaults to the principal's own id.
	balResp, err := h.GetWalletBalance(ctx, &paymentv1.GetWalletBalanceRequest{})
	if err != nil {
		t.Fatalf("GetWalletBalance failed: %v", err)
	}
	if balResp.GetBalance() != 1000000 {
		t.Errorf("want balance 1000000, got %d", balResp.GetBalance())
	}

	// RequestPayout books a PENDING debit.
	if _, err := h.RequestPayout(ctx, bankReq("", 250000)); err != nil {
		t.Fatalf("RequestPayout failed: %v", err)
	}

	// ListLedgerEntries returns both entries with a total.
	listResp, err := h.ListLedgerEntries(ctx, &paymentv1.ListLedgerEntriesRequest{
		Page: &commonv1.PageRequest{PageSize: 10},
	})
	if err != nil {
		t.Fatalf("ListLedgerEntries failed: %v", err)
	}
	if listResp.GetPage().GetTotal() != 2 {
		t.Errorf("want total 2, got %d", listResp.GetPage().GetTotal())
	}
	if len(listResp.GetEntries()) != 2 {
		t.Fatalf("want 2 entries, got %d", len(listResp.GetEntries()))
	}
	if e := listResp.GetEntries()[0]; e.GetEntryType() != paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PAYOUT || e.GetEntryStatus() != paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_PENDING || e.GetAmount() != -250000 {
		t.Errorf("newest entry = %v, want a PENDING PAYOUT of -250000", e)
	}
}

func TestPaymentHandler_WalletLedger_AnonymousRejected(t *testing.T) {
	h, _ := setupLedgerHandler(t)

	// No principal in context => Unauthenticated, no panic.
	_, err := h.GetWalletBalance(context.Background(), &paymentv1.GetWalletBalanceRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated, got %v", err)
	}

	_, err = h.RequestPayout(context.Background(), bankReq("", 100))
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated for payout, got %v", err)
	}

	_, err = h.ListLedgerEntries(context.Background(), &paymentv1.ListLedgerEntriesRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated for list, got %v", err)
	}
}

func TestPaymentHandler_WalletLedger_CrossSellerIsolation(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	ctx := authCtx("seller-1")

	for seller, amount := range map[string]int64{"seller-1": 100, "seller-2": 999} {
		if err := ledger.BookReleased(seller, amount); err != nil {
			t.Fatal(err)
		}
	}

	// Explicit seller_id scopes the query; seller-1 never sees seller-2's entries.
	resp, err := h.ListLedgerEntries(ctx, &paymentv1.ListLedgerEntriesRequest{
		SellerId: "seller-1",
		Page:     &commonv1.PageRequest{PageSize: 10},
	})
	if err != nil {
		t.Fatalf("ListLedgerEntries failed: %v", err)
	}
	if resp.GetPage().GetTotal() != 1 {
		t.Errorf("want total 1 for seller-1, got %d", resp.GetPage().GetTotal())
	}
	for _, e := range resp.GetEntries() {
		if e.GetSellerId() != "seller-1" {
			t.Errorf("cross-seller leak: %s", e.GetSellerId())
		}
	}
}

func book(t *testing.T, ledger *fake.InMemoryLedgerRepository, b books.Batch, ok bool) {
	t.Helper()
	if !ok {
		t.Fatal("nothing to write")
	}
	if _, err := ledger.Book(b); err != nil {
		t.Fatal(err)
	}
}

func TestEveryLineOfTheLedgerHasItsContractValue(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	undo := books.Undo{
		ID: "rpc:u", OrderID: "o-u", SellerID: "s", Money: 1000, Xu: 100, Voucher: 100, Goods: 1100, GoodsPaid: 1100, GoodsUndone: 1100,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
	}
	cash := undo
	cash.ID, cash.Channel = "rpc:c", orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	type written struct {
		b  books.Batch
		ok bool
	}
	of := func(b books.Batch, ok bool) written { return written{b, ok} }
	for _, w := range []written{
		of(books.Sale{OrderID: "o-s", SellerID: "s", Money: 1000, Commission: 50}.Batch()),
		of(books.Sale{OrderID: "o-c", SellerID: "s", Xu: 10, Cash: true}.Batch()),
		of(undo.Batch(50)),
		of(cash.Batch(0)),
		of(undo.Compensation(30)),
		of(undo.CompensationCash()),
		of(undo.CompensationBack(30)),
		of(books.PayoutBatch("p", "s", 5), true),
		of(books.PayoutBackBatch("p", "s", 5), true),
		of(books.FeeBatch("s", "f", 5), true),
		of(books.PayoutUnclaimedBatch("q", "s", 5), true),
		of(books.CorrectionBatch(books.KindAdjustment, "a", "s", "o-s", -5), true),
		of(books.CorrectionBatch(books.KindRepayment, "b", "s", "", 5), true),
		of(books.CorrectionBatch(books.KindWriteOff, "c", "s", "", 5), true),
	} {
		book(t, ledger, w.b, w.ok)
	}
	res, err := h.ListLedgerEntries(authCtx("s"), &paymentv1.ListLedgerEntriesRequest{Page: &commonv1.PageRequest{PageSize: 100}})
	if err != nil {
		t.Fatal(err)
	}
	types := map[paymentv1.WalletTransactionType]bool{}
	for _, e := range res.GetEntries() {
		if e.GetEntryType() == paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_UNSPECIFIED ||
			e.GetEntryStatus() == paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_UNSPECIFIED || e.GetId() == "" || e.GetCreatedAt() == nil {
			t.Errorf("line %v has no value of the contract", e)
		}
		types[e.GetEntryType()] = true
	}
	if len(types) != 14 {
		t.Errorf("%d types listed, want 14: %v", len(types), types)
	}
}

func TestTheLinesOfAnOrder(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	sale, ok := books.Sale{OrderID: "o1", SellerID: "seller-S", Money: 392000, Xu: 37000, Voucher: 50000, Commission: 22350, RateBps: 500}.Batch()
	book(t, ledger, sale, ok)
	undo, ok := books.Undo{
		ID: "return:r1", OrderID: "o1", SellerID: "seller-S", Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		Money: 75290, Xu: 7106, Voucher: 10377, Goods: 82396, GoodsPaid: 397000, GoodsUndone: 82396,
	}.Batch(22350)
	book(t, ledger, undo, ok)
	res, err := h.ListLedgerEntries(userCtx("seller-S"), &paymentv1.ListLedgerEntriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, e := range res.GetEntries() {
		got[e.GetReferenceId()+" "+strings.TrimPrefix(e.GetEntryType().String(), "WALLET_TRANSACTION_TYPE_")] += e.GetAmount()
		if e.GetEntryStatus() != paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_COMPLETED {
			t.Errorf("line %v is not completed", e)
		}
	}
	want := map[string]int64{
		"o1 ORDER_SETTLEMENT": 479000, "o1 COMMISSION": -22350,
		"return:r1 REFUND_DEDUCTION": -75290, "return:r1 XU_CLAWBACK": -7106,
		"return:r1 PLATFORM_VOUCHER_CLAWBACK": -10377, "return:r1 COMMISSION_REVERSAL": 4638,
	}
	if !maps.Equal(got, want) || len(res.GetEntries()) != len(want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestALineNamesItsBatchAndItsOrder(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	sale, ok := books.Sale{OrderID: "o1", SellerID: "s", Money: 500000, Commission: 25000, RateBps: 500}.Batch()
	book(t, ledger, sale, ok)
	book(t, ledger, books.PayoutBatch("p", "s", 200000), true)
	book(t, ledger, books.CorrectionBatch(books.KindAdjustment, "a", "s", "o1", -1000), true)
	res, err := h.ListLedgerEntries(userCtx("s"), &paymentv1.ListLedgerEntriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range res.GetEntries() {
		got = append(got, fmt.Sprintf("%s %s %d %q", e.GetBatchId(),
			strings.TrimPrefix(e.GetEntryType().String(), "WALLET_TRANSACTION_TYPE_"), e.GetBatchAmount(), e.GetOrderId()))
	}
	slices.Sort(got)
	want := []string{
		`adjustment:a ADJUSTMENT -1000 "o1"`, `payout:p PAYOUT -200000 ""`,
		`sale:o1 COMMISSION 475000 "o1"`, `sale:o1 ORDER_SETTLEMENT 475000 "o1"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestListLedgerEntriesReportsClawbackType(t *testing.T) {
	f := newSettlementFixture(t)
	f.voucherSale(t, "order-V")
	f.undo(t, "order-V", "R1", 128000, 0, 4000)
	resp, err := f.h.ListLedgerEntries(userCtx("seller-S"), &paymentv1.ListLedgerEntriesRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var claws []*paymentv1.WalletEntry
	for _, e := range resp.GetEntries() {
		if e.GetEntryType() == paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK {
			claws = append(claws, e)
		}
	}
	if len(claws) != 1 || claws[0].GetAmount() != -4000 || claws[0].GetReferenceId() != "rpc:R1" {
		t.Fatalf("clawback entries %v, want one of -4000 ref rpc:R1", claws)
	}
}

func TestListLedgerEntriesOtherSellerDenied(t *testing.T) {
	f := newSettlementFixture(t)
	f.voucherSale(t, "order-V")
	_, err := f.h.ListLedgerEntries(userCtx("seller-X"), &paymentv1.ListLedgerEntriesRequest{SellerId: "seller-S"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied, got %v", err)
	}
}
