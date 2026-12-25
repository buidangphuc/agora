package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type queueFixture struct {
	h    *rpc.Handler
	st   *stores
	sink *auditSink
}

func newQueueFixture(t *testing.T) queueFixture {
	t.Helper()
	st, sink := newStores(), &auditSink{}
	svc := st.service(t, nil, payment.WithPayoutHold(7*24*time.Hour))
	return queueFixture{h: newHandler(t, svc, sink), st: st, sink: sink}
}

func (f queueFixture) credit(t *testing.T, seller string, amount int64, age time.Duration) {
	t.Helper()
	if _, err := f.st.ledger.AppendEntry(context.Background(), store.LedgerEntry{
		SellerID: seller, Type: store.LedgerTypeOrderSettlement, Amount: amount,
		Status: store.LedgerStatusCompleted, CreatedAt: time.Now().Add(-age),
	}); err != nil {
		t.Fatal(err)
	}
}

func (f queueFixture) deduct(t *testing.T, seller string, amount int64) {
	t.Helper()
	if _, err := f.st.ledger.AppendEntry(context.Background(), store.LedgerEntry{
		SellerID: seller, Type: store.LedgerTypeRefundDeduction, Amount: -amount, Status: store.LedgerStatusCompleted,
	}); err != nil {
		t.Fatal(err)
	}
}

func (f queueFixture) request(t *testing.T, seller string, amount int64) string {
	t.Helper()
	req := bankReq(seller, amount)
	req.AccountNumber = "0123456789"
	res, err := f.h.RequestPayout(sellerCtx(seller), req)
	if err != nil {
		t.Fatalf("RequestPayout: %v", err)
	}
	return res.GetPayout().GetId()
}

func (f queueFixture) resolve(id string, outcome paymentv1.PayoutOutcome, reason string) (*paymentv1.PayoutRequest, error) {
	res, err := f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: outcome, Reason: reason})
	return res.GetPayout(), err
}

func (f queueFixture) list(t *testing.T, st paymentv1.PayoutStatus) []*paymentv1.PayoutQueueRow {
	t.Helper()
	res, err := f.h.ListPayouts(adminCtx(), &paymentv1.ListPayoutsRequest{Status: st})
	if err != nil {
		t.Fatalf("ListPayouts(%s): %v", st, err)
	}
	return res.GetRows()
}

const (
	settledLongAgo = 30 * 24 * time.Hour
	completed      = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED
	rejected       = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED
)

func reasonOf(err error) string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetDomain() + "/" + info.GetReason()
		}
	}
	return ""
}

func TestListPayoutsNeedsAdmin(t *testing.T) {
	f := newQueueFixture(t)
	req := &paymentv1.ListPayoutsRequest{Status: paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING}
	for name, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"seller":       {sellerCtx("seller-1"), codes.PermissionDenied},
		"service":      {resolverServiceCtx("payment:write"), codes.PermissionDenied},
		"anonymous":    {principalCtx("anonymous", auth.TypeAnonymous), codes.Unauthenticated},
		"no principal": {context.Background(), codes.Unauthenticated},
		"admin":        {adminCtx(), codes.OK},
	} {
		if _, err := f.h.ListPayouts(tc.ctx, req); status.Code(err) != tc.want {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestListPayoutsRejectsAnInvalidRequest(t *testing.T) {
	f := newQueueFixture(t)
	pending := paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING
	for name, req := range map[string]*paymentv1.ListPayoutsRequest{
		"no status":      {},
		"unknown status": {Status: 99},
		"not base64":     {Status: pending, Page: &commonv1.PageRequest{Cursor: "!!!"}},
		"foreign cursor": {Status: pending, Page: &commonv1.PageRequest{Cursor: "bzoxMA"}},
	} {
		if _, err := f.h.ListPayouts(adminCtx(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
}

func TestListPayoutsReturnsBalanceAndCanComplete(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, settledLongAgo)
	f.credit(t, "seller-b", 100, settledLongAgo)
	covered := f.request(t, "seller-a", 200)
	short := f.request(t, "seller-b", 100)
	f.deduct(t, "seller-b", 100)
	f.credit(t, "seller-b", 200, time.Minute)

	rows := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING)
	if len(rows) != 2 || rows[0].GetPayout().GetId() != covered || rows[1].GetPayout().GetId() != short {
		t.Fatalf("rows = %v, want %s then %s", rows, covered, short)
	}
	if rows[0].GetSellerBalance() != 300 || !rows[0].GetCanComplete() {
		t.Errorf("covered row = %v, want balance 300 and can_complete", rows[0])
	}
	if rows[1].GetSellerBalance() != 100 || rows[1].GetCanComplete() {
		t.Errorf("short row = %v, want balance 100 and not can_complete", rows[1])
	}
}

func TestListPayoutsPagesWithTheCursor(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, settledLongAgo)
	want := []string{f.request(t, "seller-a", 10), f.request(t, "seller-a", 20), f.request(t, "seller-a", 30)}
	var got []string
	cursor := ""
	for range want {
		res, err := f.h.ListPayouts(adminCtx(), &paymentv1.ListPayoutsRequest{
			Status: paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING, Page: &commonv1.PageRequest{PageSize: 2, Cursor: cursor},
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.GetPage().GetTotal() != 3 {
			t.Fatalf("total = %d, want 3", res.GetPage().GetTotal())
		}
		for _, r := range res.GetRows() {
			got = append(got, r.GetPayout().GetId())
		}
		if cursor = res.GetPage().GetNextCursor(); cursor == "" {
			break
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("pages = %v, want %v", got, want)
	}
}

func TestListPayoutsMasksResolvedAccountNumbers(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, settledLongAgo)
	id := f.request(t, "seller-a", 100)
	if got := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING)[0].GetPayout().GetAccountNumber(); got != "0123456789" {
		t.Fatalf("PENDING account number = %q, want it complete", got)
	}
	answer, err := f.resolve(id, completed, "")
	if err != nil {
		t.Fatal(err)
	}
	row := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED)[0]
	for name, got := range map[string]string{"resolve answer": answer.GetAccountNumber(), "COMPLETED row": row.GetPayout().GetAccountNumber()} {
		if got != "******6789" {
			t.Errorf("%s account number = %q, want ******6789", name, got)
		}
	}
	if row.GetCanComplete() {
		t.Error("a COMPLETED payout reads can_complete")
	}
}

func TestAResolvedPayoutShowsAtMostTheLastFourOfALongerAccountNumber(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, settledLongAgo)
	for number, want := range map[string]string{
		"7":              "*",
		"1234":           "****",
		"12345":          "*2345",
		"số9":            "***",
		"tàikhoản":       "****hoản",
		store.MaskedText: store.MaskedText,
	} {
		req := bankReq("seller-a", 10)
		req.AccountNumber = number
		res, err := f.h.RequestPayout(sellerCtx("seller-a"), req)
		if err != nil {
			t.Fatalf("RequestPayout: %v", err)
		}
		answer, err := f.resolve(res.GetPayout().GetId(), completed, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := answer.GetAccountNumber(); got != want {
			t.Errorf("resolved %q shows %q, want %q", number, got, want)
		}
	}
}

func TestResolvePayoutShortBalanceCarriesItsReason(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, settledLongAgo)
	id := f.request(t, "seller-a", 100)
	f.deduct(t, "seller-a", 100)
	_, err := f.resolve(id, completed, "")
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "payment/SELLER_BALANCE_SHORT" {
		t.Fatalf("COMPLETED: %v reason %q, want FailedPrecondition payment/SELLER_BALANCE_SHORT", err, reasonOf(err))
	}
	if _, err := f.resolve(id, rejected, "refunded"); err != nil {
		t.Fatalf("REJECTED: %v", err)
	}
}

func TestResolvePayoutOtherOutcomeCarriesItsReason(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, settledLongAgo)
	id := f.request(t, "seller-a", 100)
	if _, err := f.resolve(id, completed, ""); err != nil {
		t.Fatal(err)
	}
	_, err := f.resolve(id, rejected, "too late")
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "payment/PAYOUT_NOT_PENDING" {
		t.Fatalf("other outcome: %v reason %q, want FailedPrecondition payment/PAYOUT_NOT_PENDING", err, reasonOf(err))
	}
}

func TestResolvePayoutRejectedNeedsAReason(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, settledLongAgo)
	id := f.request(t, "seller-a", 100)
	for _, reason := range []string{"", "   "} {
		if _, err := f.resolve(id, rejected, reason); status.Code(err) != codes.InvalidArgument {
			t.Errorf("REJECTED with reason %q: %v, want InvalidArgument", reason, err)
		}
	}
	if n := len(f.sink.recorded()); n != 0 {
		t.Errorf("audit events = %d, want 0", n)
	}
	if n := len(f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING)); n != 1 {
		t.Errorf("pending payouts = %d, want 1", n)
	}
}

func TestListPayoutHistoryShowsTheResolution(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, settledLongAgo)
	id := f.request(t, "seller-a", 60)
	open := f.request(t, "seller-a", 40)
	if _, err := f.resolve(id, rejected, "Sai số tài khoản"); err != nil {
		t.Fatal(err)
	}
	hist, err := f.h.ListPayoutHistory(sellerCtx("seller-a"), &paymentv1.ListPayoutHistoryRequest{})
	if err != nil || len(hist.GetPayouts()) != 2 {
		t.Fatalf("history = %v err=%v", hist, err)
	}
	for _, p := range hist.GetPayouts() {
		switch p.GetId() {
		case id:
			if p.GetResolutionReason() != "Sai số tài khoản" || time.Since(p.GetResolvedAt().AsTime()).Abs() > time.Minute {
				t.Errorf("rejected payout = %v, want its reason and resolve time", p)
			}
		case open:
			if p.GetResolutionReason() != "" || p.GetResolvedAt() != nil {
				t.Errorf("open payout = %v, want no resolution", p)
			}
		}
	}
}

func TestRequestedPayoutIsQueuedWithItsLedgerEntry(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, settledLongAgo)
	id := f.request(t, "seller-a", 100)
	if rows := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING); len(rows) != 1 || rows[0].GetPayout().GetId() != id {
		t.Fatalf("queue = %v, want the payout %s", rows, id)
	}
	stored, err := f.st.wallets.GetPayoutRequest(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	entries, _, err := f.st.ledger.ListEntries(context.Background(), "seller-a", 0, 10)
	if err != nil || entries[0].ID != stored.LedgerEntryID || entries[0].Type != store.LedgerTypePayout || entries[0].Amount != -100 {
		t.Fatalf("newest entry = %+v err=%v, want the PAYOUT debit %s", entries, err, stored.LedgerEntryID)
	}
}

func TestResolvePayoutRepeatSaysAlreadyResolved(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	for outcome, reason := range map[paymentv1.PayoutOutcome]string{completed: "", rejected: "Sai số tài khoản"} {
		id := pendingPayout(t, f, "seller-1")
		for i, admin := range []string{"admin-1", "admin-2"} {
			res, err := f.h.ResolvePayout(principalCtx(admin, auth.TypeUser, "admin"), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: outcome, Reason: reason})
			if err != nil {
				t.Fatalf("%s by %s: %v", outcome, admin, err)
			}
			if want := i == 1; res.GetAlreadyResolved() != want {
				t.Errorf("%s by %s: already_resolved = %t, want %t", outcome, admin, res.GetAlreadyResolved(), want)
			}
		}
	}
}
