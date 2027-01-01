package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	typeSale             = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT
	typeCommission       = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION
	typeRefund           = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION
	typeCommissionBack   = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION_REVERSAL
	typeVoucherClawback  = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK
	typeXuClawback       = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_XU_CLAWBACK
	typeCompensation     = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMPENSATION
	typeAdjustment       = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ADJUSTMENT
	typeCodPlatformShare = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COD_PLATFORM_SHARE
)

func entryOf(id string, kind books.Kind, seller string, lines ...books.Line) books.Batch {
	return books.Batch{ID: id, Kind: kind, SellerID: seller, OrderID: "o", ReferenceID: id, Lines: lines}
}

func recordOf(batches ...books.Batch) store.StatementRecord {
	r := store.StatementRecord{OrderID: "o"}
	for i, b := range batches {
		r.Batches = append(r.Batches, store.BookedBatch{Batch: b, At: time.Unix(int64(i+1), 0)})
	}
	return r
}

func statementSale(seller string, money, commission int64) books.Batch {
	b, _ := books.Sale{OrderID: "o", SellerID: seller, Money: money, Commission: commission, RateBps: 500}.Batch()
	return b
}

func statementFor(t *testing.T, r store.StatementRecord, user string, staff bool) store.OrderStatement {
	t.Helper()
	s, err := store.StatementFor(r, store.StatementReader{UserID: user, Staff: staff})
	if err != nil {
		t.Fatalf("statement of %q (staff %v): %v", user, staff, err)
	}
	return s
}

func amountsOf(es []store.LedgerEntry) []store.StatementTotal {
	var out []store.StatementTotal
	for _, e := range es {
		out = append(out, store.StatementTotal{Type: paymentv1.WalletTransactionType(paymentv1.WalletTransactionType_value["WALLET_TRANSACTION_TYPE_"+e.Type]), Amount: e.Amount})
	}
	return out
}

func wantLines(t *testing.T, s store.OrderStatement, net int64, lines ...store.StatementTotal) {
	t.Helper()
	if got := amountsOf(s.Entries); !slices.Equal(got, lines) || s.Net != net {
		t.Fatalf("lines %v net %d, want %v net %d", got, s.Net, lines, net)
	}
}

func total(typ paymentv1.WalletTransactionType, amount int64) store.StatementTotal {
	return store.StatementTotal{Type: typ, Amount: amount}
}

func TestTheStatementOfTheWorkedOrder(t *testing.T) {
	sale, _ := books.Sale{OrderID: "o", SellerID: "s", Money: 392000, Xu: 37000, Voucher: 50000, Commission: 22350, RateBps: 500}.Batch()
	back := entryOf("undo:r", books.KindUndo, "s",
		books.Line{Account: books.Seller, Amount: -(75290 + 7106 + 10377 - 4638)}, books.Line{Account: books.BuyerMoney, Amount: 75290},
		books.Line{Account: books.XuCost, Amount: 7106}, books.Line{Account: books.VoucherCost, Amount: 10377},
		books.Line{Account: books.Commission, Amount: -4638})
	s := statementFor(t, recordOf(sale, back), "s", false)
	want := []store.StatementTotal{
		total(typeSale, 479000), total(typeCommission, -22350), total(typeRefund, -75290),
		total(typeCommissionBack, 4638), total(typeVoucherClawback, -10377), total(typeXuClawback, -7106),
	}
	wantLines(t, s, 368515, want...)
	if !slices.Equal(s.Totals, want) || s.CommissionRateBps != 500 || s.XuCredited != 37000 || s.Cash != nil || s.ReleasedAt != nil ||
		s.SellerID != "s" || s.OrderID != "o" || len(s.OtherSellerIDs) != 0 {
		t.Fatalf("statement %+v", s)
	}
	first := s.Entries[0]
	if first != store.NewWalletEntry("s", "sale:o", "o", "o", typeSale, 479000, 456650, 0, time.Unix(1, 0)) {
		t.Fatalf("first line %+v", first)
	}
}

func TestEveryKindOfAnOrderIsInItsStatement(t *testing.T) {
	paid := entryOf("g:compensation", books.KindCompensation, "s",
		books.Line{Account: books.Seller, Amount: 100}, books.Line{Account: books.Compensation, Amount: -100})
	taken := entryOf("r:compensation-back", books.KindCompensationBack, "s",
		books.Line{Account: books.Seller, Amount: -100}, books.Line{Account: books.Compensation, Amount: 100})
	fix := books.CorrectionBatch(books.KindAdjustment, "a", "s", "o", -1000)
	s := statementFor(t, recordOf(statementSale("s", 5000, 0), paid, taken, fix), "s", false)
	wantLines(t, s, 4000, total(typeSale, 5000), total(typeCompensation, 100), total(typeCompensation, -100), total(typeAdjustment, -1000))
	want := []store.StatementTotal{total(typeSale, 5000), total(typeCompensation, 0), total(typeAdjustment, -1000)}
	if !slices.Equal(s.Totals, want) {
		t.Fatalf("totals %v, want %v", s.Totals, want)
	}
}

func TestACashOrderWithXuAndVoucherHasLinesAndCash(t *testing.T) {
	sale, _ := books.Sale{OrderID: "o", SellerID: "s", Xu: 7106, Voucher: 10377, Cash: true}.Batch()
	r := recordOf(sale)
	r.CashSale = &store.CodSale{OrderID: "o", SellerID: "s", Cash: 300000, Xu: 7106, Voucher: 10377}
	r.Undos = []store.StatementUndo{{SellerID: "s", GivenBack: 300}, {SellerID: "s", GivenBack: 200}, {SellerID: "x", GivenBack: 9}}
	s := statementFor(t, r, "s", false)
	wantLines(t, s, 17483, total(typeCodPlatformShare, 17483))
	if s.XuCredited != 7106 || s.CommissionRateBps != 0 || s.Cash == nil || *s.Cash != (store.StatementCash{Received: 300000, GivenBack: 500}) {
		t.Fatalf("statement %+v cash %+v", s, s.Cash)
	}
}

func TestOrdersWithoutASaleHaveAStatement(t *testing.T) {
	lost := entryOf("r:compensation", books.KindCompensation, "s",
		books.Line{Account: books.Seller, Amount: 300000}, books.Line{Account: books.Compensation, Amount: -300000})
	s := statementFor(t, recordOf(lost), "s", false)
	wantLines(t, s, 300000, total(typeCompensation, 300000))
	if s.Cash != nil {
		t.Fatalf("cash of a lost parcel %+v", s.Cash)
	}
	cancelled := store.StatementRecord{OrderID: "o", Undos: []store.StatementUndo{{SellerID: "s"}}}
	s = statementFor(t, cancelled, "s", false)
	if len(s.Entries) != 0 || len(s.Totals) != 0 || s.Net != 0 || s.Cash != nil || s.SellerID != "s" {
		t.Fatalf("unpaid cancel %+v", s)
	}
}

func TestWhichSellerStaffRead(t *testing.T) {
	released := time.Unix(9, 0)
	r := recordOf(statementSale("batch", 100, 0), statementSale("second", 100, 0))
	r.CashSale = &store.CodSale{OrderID: "o", SellerID: "cash"}
	r.ReleasedTo, r.ReleasedAt = "release", &released
	r.Undos = []store.StatementUndo{{SellerID: "undo"}, {SellerID: "undo-2"}}
	for _, step := range []struct {
		want   string
		others []string
		drop   func()
	}{
		{"cash", []string{"batch", "second"}, func() { r.CashSale = nil }},
		{"release", []string{"batch", "second"}, func() { r.ReleasedTo, r.ReleasedAt = "", nil }},
		{"batch", []string{"second"}, func() { r.Batches = nil }},
		{"undo", nil, func() { r.Undos = nil }},
	} {
		s := statementFor(t, r, "staff", true)
		if s.SellerID != step.want || !slices.Equal(s.OtherSellerIDs, step.others) {
			t.Fatalf("staff read %s with %v, want %s with %v", s.SellerID, s.OtherSellerIDs, step.want, step.others)
		}
		step.drop()
	}
	if _, err := store.StatementFor(r, store.StatementReader{UserID: "staff", Staff: true}); !errors.Is(err, store.ErrNoStatement) {
		t.Fatalf("no row left: %v", err)
	}
}

func TestStaffWhoSellReadTheirOwnStatement(t *testing.T) {
	released := time.Unix(9, 0)
	r := recordOf(statementSale("b", 100, 0), statementSale("me", 70, 0))
	r.ReleasedTo, r.ReleasedAt = "b", &released
	s := statementFor(t, r, "me", true)
	if s.SellerID != "me" || s.Net != 70 || !slices.Equal(s.OtherSellerIDs, []string{"b"}) || s.ReleasedAt == nil || !s.ReleasedAt.Equal(released) {
		t.Fatalf("statement %+v", s)
	}
	if s := statementFor(t, r, "me", false); len(s.OtherSellerIDs) != 0 {
		t.Fatalf("a seller is told of others: %v", s.OtherSellerIDs)
	}
	for _, reader := range []store.StatementReader{{}, {UserID: "x"}} {
		if _, err := store.StatementFor(r, reader); !errors.Is(err, store.ErrNoStatement) {
			t.Fatalf("%+v: %v", reader, err)
		}
	}
}

func brokenBatch(seller string) books.Batch {
	return entryOf("broken", books.KindSale, seller, books.Line{Account: books.Seller, Amount: 5}, books.Line{Account: books.Fee, Amount: -5})
}

func TestAnAccountWithoutALineFailsTheStatement(t *testing.T) {
	_, err := store.StatementFor(recordOf(brokenBatch("s")), store.StatementReader{UserID: "s"})
	if err == nil || errors.Is(err, store.ErrNoStatement) {
		t.Fatalf("err %v", err)
	}
	for _, part := range []string{"broken", "sale", "fee"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("%q does not name %q", err, part)
		}
	}
}

func TestAFaultOfOneSellerFailsOnlyHisStatement(t *testing.T) {
	r := recordOf(statementSale("a", 100, 0), brokenBatch("b"))
	wantLines(t, statementFor(t, r, "a", false), 100, total(typeSale, 100))
	if _, err := store.StatementFor(r, store.StatementReader{UserID: "b"}); err == nil {
		t.Fatal("b reads a statement with money left out")
	}
}
