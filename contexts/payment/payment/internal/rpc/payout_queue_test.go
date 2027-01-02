package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type queueFixture struct {
	h    *rpc.Handler
	st   *stores
	sink *auditSink
}

func newQueueFixture(t *testing.T) queueFixture {
	t.Helper()
	st, sink := newStores(), &auditSink{}
	svc := st.service(t, nil)
	return queueFixture{h: newHandler(t, svc, sink), st: st, sink: sink}
}

func (f queueFixture) credit(t *testing.T, seller string, amount int64, released bool) {
	t.Helper()
	order := uuid.NewString()
	sale, _ := books.Sale{OrderID: order, SellerID: seller, Money: amount}.Batch()
	if _, err := f.st.ledger.Book(sale); err != nil {
		t.Fatal(err)
	}
	if released {
		f.st.ledger.Release(order, seller, time.Now())
	}
}

func (f queueFixture) deduct(t *testing.T, seller string, amount int64) {
	t.Helper()
	undo, _ := books.Undo{
		ID: "rpc:" + uuid.NewString(), OrderID: uuid.NewString(), SellerID: seller,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, Money: amount,
	}.Batch(0)
	if _, err := f.st.ledger.Book(undo); err != nil {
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

func decision(id string, outcome paymentv1.PayoutOutcome) *paymentv1.ResolvePayoutRequest {
	req := &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: outcome}
	switch outcome {
	case rejected:
		req.RejectReason = paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_OTHER
	case failed:
		req.Failure = notSent
	}
	return req
}

func (f queueFixture) send(req *paymentv1.ResolvePayoutRequest) (*paymentv1.PayoutRequest, error) {
	res, err := f.h.ResolvePayout(adminCtx(), req)
	return res.GetPayout(), err
}

func (f queueFixture) resolve(id string, outcome paymentv1.PayoutOutcome) (*paymentv1.PayoutRequest, error) {
	return f.send(decision(id, outcome))
}

func (f queueFixture) must(t *testing.T, id string, outcomes ...paymentv1.PayoutOutcome) *paymentv1.PayoutRequest {
	t.Helper()
	var last *paymentv1.PayoutRequest
	for _, outcome := range outcomes {
		p, err := f.resolve(id, outcome)
		if err != nil {
			t.Fatalf("%s: %v", outcome, err)
		}
		last = p
	}
	return last
}

func (f queueFixture) returnedByBank(t *testing.T, id string) *paymentv1.PayoutRequest {
	t.Helper()
	req := decision(id, failed)
	req.Failure = returned
	p, err := f.send(req)
	if err != nil {
		t.Fatalf("return: %v", err)
	}
	return p
}

func (f queueFixture) search(t *testing.T, req *paymentv1.ListPayoutsRequest) []*paymentv1.PayoutQueueRow {
	t.Helper()
	res, err := f.h.ListPayouts(adminCtx(), req)
	if err != nil {
		t.Fatalf("ListPayouts(%v): %v", req, err)
	}
	return res.GetRows()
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
	approved  = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED
	completed = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED
	failed    = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED
	rejected  = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED

	notSent  = paymentv1.PayoutFailure_PAYOUT_FAILURE_NOT_SENT
	returned = paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK

	pendingStatus    = paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING
	processingStatus = paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING
	completedStatus  = paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED
	rejectedStatus   = paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED
	failedStatus     = paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED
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
	code := "AGR0123456789AB"
	for name, req := range map[string]*paymentv1.ListPayoutsRequest{
		"no filter":            {},
		"status and code":      {Status: pendingStatus, TransferCode: code},
		"status and unclaimed": {Status: pendingStatus, Unclaimed: true},
		"code and unclaimed":   {TransferCode: code, Unclaimed: true},
		"unknown status":       {Status: 99},
		"short code":           {TransferCode: "AGR0123"},
		"sign no code has":     {TransferCode: "AGR0123456789A-"},
		"letter no code has":   {TransferCode: "AGR0123456789AI"},
		"not base64":           {Status: pendingStatus, Page: &commonv1.PageRequest{Cursor: "!!!"}},
		"foreign cursor":       {Status: pendingStatus, Page: &commonv1.PageRequest{Cursor: "bzoxMA"}},
	} {
		if _, err := f.h.ListPayouts(adminCtx(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
	if rows := f.search(t, &paymentv1.ListPayoutsRequest{TransferCode: code}); len(rows) != 0 {
		t.Errorf("an unknown code lists %v, want nothing", rows)
	}
}

func TestListPayoutsReturnsBalanceAndCanApprove(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	f.credit(t, "seller-b", 100, true)
	f.credit(t, "seller-c", 500, true)
	covered := f.request(t, "seller-a", 200)
	sent := f.request(t, "seller-a", 100)
	f.must(t, sent, approved)
	short := f.request(t, "seller-b", 100)
	f.deduct(t, "seller-b", 100)
	f.credit(t, "seller-b", 200, false)
	erased := f.request(t, "seller-c", 100)
	if err := f.st.wallets.EraseAccount(context.Background(), "seller-c"); err != nil {
		t.Fatal(err)
	}

	rows := f.list(t, pendingStatus)
	if len(rows) != 3 || rows[0].GetPayout().GetId() != covered || rows[1].GetPayout().GetId() != short || rows[2].GetPayout().GetId() != erased {
		t.Fatalf("rows = %v, want %s, %s, %s", rows, covered, short, erased)
	}
	for i, want := range []struct {
		balance    int64
		canApprove bool
	}{{200, true}, {100, false}, {400, false}} {
		if rows[i].GetSellerBalance() != want.balance || rows[i].GetCanApprove() != want.canApprove || rows[i].GetCanComplete() != want.canApprove {
			t.Errorf("row %d = %v, want balance %d and can_approve %t", i, rows[i], want.balance, want.canApprove)
		}
	}
	processing := f.list(t, processingStatus)
	if len(processing) != 1 || processing[0].GetSellerBalance() != 200 || processing[0].GetCanApprove() {
		t.Errorf("processing rows = %v, want balance 200 and not can_approve", processing)
	}
}

func TestEveryRowCarriesBalanceAndBan(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	ids := map[paymentv1.PayoutStatus]string{}
	for _, st := range []paymentv1.PayoutStatus{pendingStatus, processingStatus, completedStatus, rejectedStatus, failedStatus} {
		ids[st] = f.request(t, "seller-a", 50)
	}
	f.must(t, ids[processingStatus], approved)
	code := f.must(t, ids[completedStatus], approved, completed).GetTransferCode()
	f.must(t, ids[rejectedStatus], rejected)
	f.must(t, ids[failedStatus], approved, failed)
	f.ban(t, "seller-a")
	check := func(name, id string, rows []*paymentv1.PayoutQueueRow) {
		if len(rows) != 1 || rows[0].GetPayout().GetId() != id || rows[0].GetSellerBalance() != 350 || !rows[0].GetSellerBanned() {
			t.Errorf("%s rows = %v, want %s with balance 350 and a ban", name, rows, id)
		}
	}
	for st, id := range ids {
		check(st.String(), id, f.list(t, st))
	}
	check("by code", ids[completedStatus], f.search(t, &paymentv1.ListPayoutsRequest{TransferCode: " " + strings.ToLower(code) + " "}))
}

func TestUnclaimedPayoutsAreListed(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	id := f.request(t, "seller-a", 100)
	f.must(t, f.request(t, "seller-a", 100), rejected)
	if err := f.st.wallets.EraseAccount(context.Background(), "seller-a"); err != nil {
		t.Fatal(err)
	}
	f.must(t, id, rejected)
	rows := f.search(t, &paymentv1.ListPayoutsRequest{Unclaimed: true})
	if len(rows) != 1 || rows[0].GetPayout().GetId() != id || !rows[0].GetPayout().GetUnclaimed() || !rows[0].GetPayout().GetAccountErased() {
		t.Fatalf("unclaimed rows = %v, want only %s", rows, id)
	}
	if p := rows[0].GetPayout(); p.GetAccountNumber() != "" || p.GetAccountName() != "" {
		t.Errorf("erased payout shows %q / %q, want nothing", p.GetAccountNumber(), p.GetAccountName())
	}
}

func TestAnApprovedPayoutThatIsNoLongerCoveredIsMarked(t *testing.T) {
	f := newQueueFixture(t)
	var ids []string
	for _, seller := range []string{"seller-x", "seller-y"} {
		f.credit(t, seller, 300_000, true)
		f.credit(t, seller, 100_000, false)
		id := f.request(t, seller, 300_000)
		f.must(t, id, approved)
		ids = append(ids, id)
	}
	f.deduct(t, "seller-x", 50_000)
	rows := f.list(t, processingStatus)
	if len(rows) != 2 || rows[0].GetSellerBalance() != 50_000 || !rows[0].GetMoneyShort() || rows[1].GetMoneyShort() {
		t.Fatalf("rows = %v, want the first short with 50000 and the second not", rows)
	}
	for _, id := range ids {
		if p := f.must(t, id, completed); p.GetStatus() != completedStatus {
			t.Errorf("%s = %s, want completed", id, p.GetStatus())
		}
	}
	for _, r := range f.list(t, completedStatus) {
		if r.GetMoneyShort() {
			t.Errorf("a completed payout reads money_short: %v", r)
		}
	}
}

func TestARulingAfterTheApprovalMarksThePayout(t *testing.T) {
	f := newQueueFixture(t)
	env := &feeEnv{settle: f.st.settlement}
	ids := map[string]string{}
	for _, seller := range []string{"seller-pending", "seller-approved"} {
		f.credit(t, seller, 300_000, true)
		f.credit(t, seller, 69_517, false)
		ids[seller] = f.request(t, seller, 300_000)
	}
	f.must(t, ids["seller-approved"], approved)
	for seller := range ids {
		env.ruleCash(t, seller, seller, 75_290)
	}
	if rows := f.list(t, pendingStatus); len(rows) != 1 || rows[0].GetCanApprove() || rows[0].GetMoneyShort() {
		t.Errorf("pending rows = %v, want one that cannot be approved", rows)
	}
	if rows := f.list(t, processingStatus); len(rows) != 1 || rows[0].GetSellerBalance() != 69_517 || !rows[0].GetMoneyShort() {
		t.Errorf("processing rows = %v, want one with 69517 and money_short", rows)
	}
	wallet := func() *paymentv1.GetWalletBalanceResponse {
		t.Helper()
		res, err := f.h.GetWalletBalance(sellerCtx("seller-approved"), &paymentv1.GetWalletBalanceRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	wantWallet(t, wallet(), 0, 69_517, 69_517)
	if p := f.must(t, ids["seller-approved"], completed); p.GetStatus() != completedStatus {
		t.Errorf("status = %s, want completed", p.GetStatus())
	}
	f.returnedByBank(t, ids["seller-approved"])
	wantWallet(t, wallet(), 224_710, 144_807, 75_290)
}

func TestListPayoutsPagesWithTheCursor(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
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
	f.credit(t, "seller-a", 500, true)
	paid := f.request(t, "seller-a", 100)
	refused := f.request(t, "seller-a", 100)
	back := f.request(t, "seller-a", 100)
	const full, masked = "0123456789", "******6789"
	read := func(name, id string, st paymentv1.PayoutStatus, answer *paymentv1.PayoutRequest, want string) {
		for _, r := range f.list(t, st) {
			if r.GetPayout().GetId() != id {
				continue
			}
			if got := r.GetPayout().GetAccountNumber(); got != want {
				t.Errorf("%s row = %q, want %q", name, got, want)
			}
		}
		if answer != nil && answer.GetAccountNumber() != want {
			t.Errorf("%s answer = %q, want %q", name, answer.GetAccountNumber(), want)
		}
	}
	read("PENDING", paid, pendingStatus, nil, full)
	read("PROCESSING", paid, processingStatus, f.must(t, paid, approved), full)
	read("COMPLETED", paid, completedStatus, f.must(t, paid, completed), masked)
	read("REJECTED", refused, rejectedStatus, f.must(t, refused, rejected), masked)
	f.must(t, back, approved, completed)
	read("FAILED", back, failedStatus, f.returnedByBank(t, back), masked)
}

func TestAResolvedPayoutShowsAtMostTheLastFourOfALongerAccountNumber(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	for number, want := range map[string]string{
		"123456":              "**3456",
		"0123456789":          "******6789",
		"1234567890123456789": "***************6789",
	} {
		req := bankReq("seller-a", 10)
		req.AccountNumber = number
		res, err := f.h.RequestPayout(sellerCtx("seller-a"), req)
		if err != nil {
			t.Fatalf("RequestPayout: %v", err)
		}
		answer := f.must(t, res.GetPayout().GetId(), approved, completed)
		if got := answer.GetAccountNumber(); got != want {
			t.Errorf("resolved %q shows %q, want %q", number, got, want)
		}
	}
}

func TestResolvePayoutShortBalanceCarriesItsReason(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, true)
	id := f.request(t, "seller-a", 100)
	f.deduct(t, "seller-a", 100)
	_, err := f.resolve(id, approved)
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "payment/SELLER_BALANCE_SHORT" {
		t.Fatalf("APPROVED: %v reason %q, want FailedPrecondition payment/SELLER_BALANCE_SHORT", err, reasonOf(err))
	}
	f.must(t, id, rejected)
}

func TestResolvePayoutOtherOutcomeCarriesItsReason(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 200, true)
	paid, waiting := f.request(t, "seller-a", 100), f.request(t, "seller-a", 100)
	f.must(t, paid, approved, completed)
	for name, c := range map[string]struct {
		id      string
		outcome paymentv1.PayoutOutcome
	}{"completed then rejected": {paid, rejected}, "completed without an approval": {waiting, completed}} {
		_, err := f.resolve(c.id, c.outcome)
		if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "payment/PAYOUT_STATE_CHANGED" {
			t.Errorf("%s: %v reason %q, want FailedPrecondition payment/PAYOUT_STATE_CHANGED", name, err, reasonOf(err))
		}
	}
}

func TestResolvePayoutRejectedNeedsAReason(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, true)
	id := f.request(t, "seller-a", 100)
	for _, typed := range []string{"", "wrong account"} {
		req := &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: rejected, Reason: typed}
		if _, err := f.send(req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("REJECTED with the typed text %q: %v, want InvalidArgument", typed, err)
		}
	}
	if n := len(f.sink.recorded()); n != 0 {
		t.Errorf("audit events = %d, want 0", n)
	}
	if n := len(f.list(t, pendingStatus)); n != 1 {
		t.Errorf("pending payouts = %d, want 1", n)
	}
}

func TestListPayoutHistoryShowsTheResolution(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 400, true)
	refused, paid, back, open := f.request(t, "seller-a", 100), f.request(t, "seller-a", 100), f.request(t, "seller-a", 100), f.request(t, "seller-a", 100)
	req := decision(refused, rejected)
	req.RejectReason = paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_WRONG_ACCOUNT
	if _, err := f.send(req); err != nil {
		t.Fatal(err)
	}
	f.must(t, paid, approved, completed)
	f.must(t, back, approved, completed)
	f.returnedByBank(t, back)
	hist, err := f.h.ListPayoutHistory(sellerCtx("seller-a"), &paymentv1.ListPayoutHistoryRequest{})
	if err != nil || len(hist.GetPayouts()) != 4 {
		t.Fatalf("history = %v err=%v", hist, err)
	}
	recent := func(at *timestamppb.Timestamp) bool { return at != nil && time.Since(at.AsTime()).Abs() < time.Minute }
	for _, p := range hist.GetPayouts() {
		if p.GetResolutionReason() != "" {
			t.Errorf("%s carries a typed reason %q", p.GetId(), p.GetResolutionReason())
		}
		var ok bool
		switch p.GetId() {
		case refused:
			ok = p.GetRejectReason() == paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_WRONG_ACCOUNT && p.GetTransferCode() == "" && recent(p.GetResolvedAt()) && p.GetPaidAt() == nil
		case paid:
			ok = p.GetTransferCode() != "" && recent(p.GetApprovedAt()) && recent(p.GetPaidAt()) && recent(p.GetResolvedAt())
		case back:
			ok = p.GetTransferCode() != "" && recent(p.GetPaidAt()) && recent(p.GetResolvedAt()) && p.GetFailure() == returned
		case open:
			ok = p.GetTransferCode() == "" && p.GetApprovedAt() == nil && p.GetPaidAt() == nil && p.GetResolvedAt() == nil &&
				p.GetFailure() == 0 && p.GetRejectReason() == 0
		}
		if !ok {
			t.Errorf("payout = %v", p)
		}
	}
}

func TestRequestedPayoutIsQueuedWithItsLedgerEntry(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 100, true)
	id := f.request(t, "seller-a", 100)
	if rows := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING); len(rows) != 1 || rows[0].GetPayout().GetId() != id {
		t.Fatalf("queue = %v, want the payout %s", rows, id)
	}
	entries, _, err := f.st.ledger.ListEntries(context.Background(), "seller-a", 0, 10)
	if err != nil || entries[0].ReferenceID != id || entries[0].Type != store.LedgerTypePayout || entries[0].Amount != -100 {
		t.Fatalf("newest entry = %+v err=%v, want the PAYOUT debit of %s", entries, err, id)
	}
}

func TestResolvePayoutRepeatSaysAlreadyResolved(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	paid, refused := pendingPayout(t, f, "seller-1"), pendingPayout(t, f, "seller-1")
	for _, step := range []struct {
		id      string
		outcome paymentv1.PayoutOutcome
	}{{paid, approved}, {paid, completed}, {refused, rejected}} {
		for i, admin := range []string{"admin-1", "admin-2"} {
			res, err := f.h.ResolvePayout(principalCtx(admin, auth.TypeUser, staffperm.PayoutDecide), decision(step.id, step.outcome))
			if err != nil {
				t.Fatalf("%s by %s: %v", step.outcome, admin, err)
			}
			if want := i == 1; res.GetAlreadyResolved() != want {
				t.Errorf("%s by %s: already_resolved = %t, want %t", step.outcome, admin, res.GetAlreadyResolved(), want)
			}
		}
	}
}
