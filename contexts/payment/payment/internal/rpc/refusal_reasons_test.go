package rpc_test

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func refusalOf(err error) string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetDomain() + "/" + info.GetReason()
		}
	}
	return ""
}

func wantRefusal(t *testing.T, what string, err error, code codes.Code, reason string) {
	t.Helper()
	if status.Code(err) != code || refusalOf(err) != "payment/"+reason {
		t.Errorf("%s: got %v with %q, want %v with payment/%s", what, err, refusalOf(err), code, reason)
	}
}

func payableOrders() *mockOrderClient {
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{}}
	for id, o := range map[string]struct {
		checkout string
		status   orderv1.OrderStatus
	}{
		"waiting":   {"c1", orderv1.OrderStatus_ORDER_STATUS_PENDING},
		"late":      {"c1", orderv1.OrderStatus_ORDER_STATUS_PENDING},
		"cancelled": {"c1", orderv1.OrderStatus_ORDER_STATUS_CANCELLED},
		"refunded":  {"c1", orderv1.OrderStatus_ORDER_STATUS_PENDING},
		"paid":      {"c1", orderv1.OrderStatus_ORDER_STATUS_PAID},
		"other":     {"c2", orderv1.OrderStatus_ORDER_STATUS_PENDING},
	} {
		orders.orders[id] = &orderv1.Order{
			Id: id, BuyerId: "buyer-1", SellerId: "seller-1", TotalAmount: 1000, Currency: "VND", CheckoutId: o.checkout,
			Status: o.status, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
		}
	}
	orders.orders["late"].PaymentDueAt = timestamppb.New(time.Now().Add(-time.Minute))
	return orders
}

func TestEachRefusedPaymentSaysWhy(t *testing.T) {
	st := newStores()
	h := newHandler(t, st.service(t, payableOrders()), permissiveAudit)
	st.store(t, store.PaymentTransaction{OrderID: "refunded", BuyerID: "buyer-1", Amount: 1000, Status: store.PaymentStatusRefunded})
	buyer := principalCtx("buyer-1", auth.TypeUser)
	for what, c := range map[string]struct {
		orders []string
		reason string
	}{
		"after the deadline": {[]string{"late"}, "PAYMENT_DEADLINE_PASSED"},
		"cancelled":          {[]string{"cancelled"}, "ORDER_NOT_AWAITING_PAYMENT"},
		"refunded":           {[]string{"refunded"}, "ORDER_NOT_AWAITING_PAYMENT"},
		"paid":               {[]string{"paid"}, "ORDER_NOT_AWAITING_PAYMENT"},
		"two checkouts":      {[]string{"waiting", "other"}, "CHECKOUT_MIXED"},
	} {
		res, err := h.StartPayment(buyer, &paymentv1.StartPaymentRequest{OrderIds: c.orders})
		wantRefusal(t, what, err, codes.FailedPrecondition, c.reason)
		if c.reason == "PAYMENT_DEADLINE_PASSED" {
			if _, perr := time.Parse(time.RFC3339, factsOf(err)["payment_due_at"]); perr != nil {
				t.Errorf("%s: payment_due_at: %v", what, perr)
			}
		}
		if res.GetAttempt() != nil {
			t.Errorf("%s: an attempt was answered", what)
		}
	}
	far := time.Now().Add(24 * time.Hour)
	attempts, err := st.attempts.ClaimAttempts(context.Background(), far, far, 10)
	if err != nil || len(attempts) != 0 {
		t.Errorf("%d attempts, %v, want none", len(attempts), err)
	}
}

func TestTheOtherRefusalsSayWhy(t *testing.T) {
	st := newStores()
	live := newHandler(t, newStores().service(t, nil, payment.WithProvider(liveProvider())), permissiveAudit)
	_, err := live.ProcessMockPayment(userCtx("buyer-1"), &paymentv1.ProcessMockPaymentRequest{TransactionId: "t1"})
	wantRefusal(t, "mock payment of a real provider", err, codes.FailedPrecondition, "MOCK_PAYMENTS_DISABLED")
	_, err = live.CompleteMockPayment(userCtx("buyer-1"), &paymentv1.CompleteMockPaymentRequest{AttemptId: "a1"})
	wantRefusal(t, "mock attempt of a real provider", err, codes.FailedPrecondition, "MOCK_PAYMENTS_DISABLED")

	q := newQueueFixture(t)
	q.credit(t, "seller-1", 500, true)
	unknown := bankReq("seller-1", 100)
	unknown.BankCode = "NOPE"
	_, err = q.h.RequestPayout(sellerCtx("seller-1"), unknown)
	wantRefusal(t, "unknown bank", err, codes.InvalidArgument, "BANK_NOT_SUPPORTED")
	first := bankReq("seller-1", 100)
	if _, err := q.h.RequestPayout(sellerCtx("seller-1"), first); err != nil {
		t.Fatal(err)
	}
	again := bankReq("seller-1", 200)
	again.IdempotencyKey = first.IdempotencyKey
	_, err = q.h.RequestPayout(sellerCtx("seller-1"), again)
	wantRefusal(t, "used payout key", err, codes.AlreadyExists, "PAYOUT_KEY_TAKEN")

	unbooked := st.handlerWith(t, storeOverrides{wallets: entrylessWallets{st.wallets}})
	_, err = unbooked.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: "p1", Outcome: rejected, RejectReason: paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_OTHER})
	wantRefusal(t, "payout without a booking", err, codes.FailedPrecondition, "PAYOUT_NOT_BOOKED")

	q.credit(t, "seller-2", 500, true)
	waiting := q.request(t, "seller-2", 100)
	_, err = q.resolve(waiting, completed)
	wantRefusal(t, "completion without an approval", err, codes.FailedPrecondition, "PAYOUT_STATE_CHANGED")
	q.must(t, waiting, approved, failed)
	_, err = q.resolve(waiting, completed)
	wantRefusal(t, "transfer of a failed payout", err, codes.FailedPrecondition, "PAYOUT_MONEY_IS_BACK")
	gone := q.request(t, "seller-2", 100)
	if err := q.st.wallets.EraseAccount(context.Background(), "seller-2"); err != nil {
		t.Fatal(err)
	}
	_, err = q.resolve(gone, approved)
	wantRefusal(t, "approval for an erased account", err, codes.FailedPrecondition, "PAYOUT_ACCOUNT_ERASED")
}

func TestAnotherPersonLearnsNothing(t *testing.T) {
	st := newStores()
	h := newHandler(t, st.service(t, payableOrders()), permissiveAudit)
	for _, id := range []string{"cancelled", "waiting"} {
		_, err := h.StartPayment(principalCtx("buyer-2", auth.TypeUser), &paymentv1.StartPaymentRequest{OrderIds: []string{id}})
		if status.Code(err) != codes.PermissionDenied || refusalOf(err) != "" {
			t.Errorf("%s: got %v with %q, want PermissionDenied without a reason", id, err, refusalOf(err))
		}
	}
}

func TestNoRefusalIsWithoutAReason(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/refusal-reasons.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Domain, Reason, Code string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, row := range rows {
		listed[row.Domain+"/"+row.Reason+"/"+row.Code] = true
	}
	for _, rule := range rpc.ErrorRules() {
		if rule.Code != codes.FailedPrecondition && rule.Code != codes.AlreadyExists && rule.Reason == "" {
			continue
		}
		if key := rule.Domain + "/" + rule.Reason + "/" + rule.Code.String(); !listed[key] {
			t.Errorf("the rule of %q answers %s, which is not in the shared table", rule.Target, key)
		}
	}
	for _, where := range bareRefusals(t, "..") {
		t.Errorf("%s refuses without a reason: make it a rule of the error table", where)
	}
}

func bareRefusals(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	files := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fun, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := fun.X.(*ast.Ident)
			code, isCode := call.Args[0].(*ast.SelectorExpr)
			if ok && pkg.Name == "status" && isCode && (code.Sel.Name == "FailedPrecondition" || code.Sel.Name == "AlreadyExists") {
				found = append(found, files.Position(call.Pos()).String())
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

type refusingCorrections struct {
	store.CorrectionStore
	err error
}

func (refusingCorrections) TargetExists(context.Context, store.AdjustmentAsked) (bool, error) {
	return true, nil
}

func (r refusingCorrections) CreateAdjustment(context.Context, store.AdjustmentAsked) (store.AdjustmentResult, error) {
	return store.AdjustmentResult{}, fmt.Errorf("create adjustment: %w", r.err)
}

func refusedCorrection(t *testing.T, cause error) error {
	t.Helper()
	h := newHandler(t, newStores().service(t, nil, payment.WithCorrections(refusingCorrections{err: cause})), permissiveAudit)
	_, err := h.CreateAdjustment(adjusterCtx(), correction("seller-1", "sale:order-1", -10, 0, "k1"))
	return err
}

func TestEachRefusedAdjustmentHasItsReason(t *testing.T) {
	for reason, c := range map[string]struct {
		cause error
		code  codes.Code
	}{
		"ADJUSTMENT_KEY_TAKEN":       {store.ErrAdjustmentKeyTaken, codes.AlreadyExists},
		"ADJUSTMENT_TARGET_UNKNOWN":  {store.ErrAdjustmentTarget, codes.FailedPrecondition},
		"ADJUSTMENT_ALREADY_MADE":    {store.ErrAdjustmentAlreadyMade, codes.FailedPrecondition},
		"ADJUSTMENT_OTHER_ITEM_OPEN": {store.ErrAdjustmentOtherItemOpen, codes.FailedPrecondition},
		"ADJUSTMENT_BOOKING_MISSING": {store.ErrAdjustmentBookingMissing, codes.FailedPrecondition},
		"ADJUSTMENT_PAYOUT_OPEN":     {store.ErrAdjustmentPayoutOpen, codes.FailedPrecondition},
		"ADJUSTMENT_BALANCE_CHANGED": {store.ErrAdjustmentBalanceChanged, codes.FailedPrecondition},
		"ADJUSTMENT_ABOVE_DEBT":      {store.ErrAdjustmentAboveDebt, codes.FailedPrecondition},
		"ADJUSTMENT_SELLER_ERASED":   {store.ErrAdjustmentSellerErased, codes.FailedPrecondition},
	} {
		wantRefusal(t, reason, refusedCorrection(t, c.cause), c.code, reason)
	}
}
