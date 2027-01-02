package edge_test

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	createAdjustmentPath  = "/platform.payment.v1.PaymentService/CreateAdjustment"
	getOrderStatementPath = "/platform.payment.v1.PaymentService/GetOrderStatement"
)

func (p *payoutUpstream) moneyCall(ctx context.Context) error {
	p.money.Add(1)
	p.note(ctx)
	return p.err
}

func (p *payoutUpstream) CreateAdjustment(ctx context.Context, in *paymentv1.CreateAdjustmentRequest, _ ...grpc.CallOption) (*paymentv1.CreateAdjustmentResponse, error) {
	p.corrected.Store(in)
	if err := p.moneyCall(ctx); err != nil {
		return nil, err
	}
	return &paymentv1.CreateAdjustmentResponse{Adjustment: &paymentv1.Adjustment{Id: "adj-1", SellerId: in.GetSellerId(), Amount: in.GetAmount()}}, nil
}

func (p *payoutUpstream) ListAdjustments(ctx context.Context, _ *paymentv1.ListAdjustmentsRequest, _ ...grpc.CallOption) (*paymentv1.ListAdjustmentsResponse, error) {
	return &paymentv1.ListAdjustmentsResponse{}, p.moneyCall(ctx)
}

func (p *payoutUpstream) ListReconciliationItems(ctx context.Context, _ *paymentv1.ListReconciliationItemsRequest, _ ...grpc.CallOption) (*paymentv1.ListReconciliationItemsResponse, error) {
	return &paymentv1.ListReconciliationItemsResponse{}, p.moneyCall(ctx)
}

func (p *payoutUpstream) ListSellerDebts(ctx context.Context, _ *paymentv1.ListSellerDebtsRequest, _ ...grpc.CallOption) (*paymentv1.ListSellerDebtsResponse, error) {
	return &paymentv1.ListSellerDebtsResponse{}, p.moneyCall(ctx)
}

func (p *payoutUpstream) GetOrderStatement(ctx context.Context, in *paymentv1.GetOrderStatementRequest, _ ...grpc.CallOption) (*paymentv1.GetOrderStatementResponse, error) {
	p.stated.Store(in)
	if err := p.moneyCall(ctx); err != nil {
		return nil, err
	}
	return &paymentv1.GetOrderStatementResponse{OrderId: in.GetOrderId(), SellerId: "s-1", Net: -7, OtherSellerIds: []string{"s-2", "s-3"}}, nil
}

func TestACorrectionReachesPaymentUnchangedAndOnce(t *testing.T) {
	up := &payoutUpstream{}
	call, f := payoutEdge(t, up, 2)
	member := f.token(t, "wallet.view", "wallet.adjust")
	body := `{"sellerId":"s-1","amount":"-120000","reason":"ADJUSTMENT_REASON_WRONG_BOOKING","idempotencyKey":"key-1",` +
		`"item":{"rule":"RECONCILIATION_RULE_SETTLEMENT_ENTRY","subjectId":"o-1"},"expectedBalance":"0",` +
		`"alsoSettles":[{"rule":"RECONCILIATION_RULE_COD_SHARE","subjectId":"o-2"}]}`

	code, got := call(createAdjustmentPath, body, member)
	if code != http.StatusOK || !strings.Contains(got, `"id":"adj-1"`) {
		t.Fatalf("CreateAdjustment = %d %s, want 200 with the adjustment of payment", code, got)
	}
	in := up.corrected.Load()
	if in.GetSellerId() != "s-1" || in.GetAmount() != -120000 || in.GetReason() != paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING ||
		in.GetIdempotencyKey() != "key-1" || in.GetItem().GetSubjectId() != "o-1" || in.ExpectedBalance == nil || in.GetExpectedBalance() != 0 ||
		len(in.GetAlsoSettles()) != 1 || in.GetAlsoSettles()[0].GetRule() != paymentv1.ReconciliationRule_RECONCILIATION_RULE_COD_SHARE || in.GetAlsoSettles()[0].GetSubjectId() != "o-2" {
		t.Fatalf("payment got %v, want the request unchanged", in)
	}
	if up.money.Load() != 1 || up.principal.Load() != "user-1" {
		t.Fatalf("payment got %d calls from %v, want one of user-1", up.money.Load(), up.principal.Load())
	}

	up.err = unavailable()
	if code, got := call(createAdjustmentPath, body, member); code != http.StatusServiceUnavailable {
		t.Fatalf("CreateAdjustment with payment down = %d %s, want 503", code, got)
	}
	if n := up.money.Load(); n != 2 {
		t.Fatalf("payment got %d calls, want 2", n)
	}
}

func TestTheStatementReachesPaymentWithTheCaller(t *testing.T) {
	up := &payoutUpstream{}
	call, f := payoutEdge(t, up, 0)
	answers := []struct {
		err      error
		code     int
		contains string
	}{
		{nil, http.StatusOK, `"s-3"]`},
		{status.Error(codes.NotFound, "statement not found"), http.StatusNotFound, "statement not found"},
		{status.Error(codes.InvalidArgument, "order_id is required"), http.StatusBadRequest, "order_id is required"},
		{status.Error(codes.Unauthenticated, "sign in first"), http.StatusUnauthorized, "sign in first"},
	}
	callers := []struct{ name, token, id, ptype string }{
		{"visitor", "", "anonymous", "anonymous"},
		{"buyer", f.tokenFor(t, "buyer-1", "user", "listing.read"), "buyer-1", "user"},
		{"seller", f.tokenFor(t, "seller-1", "user", "listing.write"), "seller-1", "user"},
		{"member", f.tokenFor(t, "member-1", "user", "payment.view"), "member-1", "user"},
	}
	sent := int64(0)
	for _, caller := range callers {
		for _, answer := range answers {
			up.err = answer.err
			code, got := call(getOrderStatementPath, `{"orderId":"o-1"}`, caller.token)
			sent++
			if code != answer.code || !strings.Contains(got, answer.contains) {
				t.Errorf("statement for %s = %d %s, want %d with %s", caller.name, code, got, answer.code, answer.contains)
			}
			if up.money.Load() != sent || up.stated.Load().GetOrderId() != "o-1" || up.principal.Load() != caller.id || up.principalType.Load() != caller.ptype {
				t.Fatalf("payment got %d calls, the last from %v (%v), want %d from %s", up.money.Load(), up.principal.Load(), up.principalType.Load(), sent, caller.id)
			}
		}
	}
}

func TestACorrectionLeavesNoValueInTheLog(t *testing.T) {
	refused, err := status.New(codes.FailedPrecondition, "the balance changed").WithDetails(
		&errdetails.ErrorInfo{Domain: "payment", Reason: "ADJUSTMENT_BALANCE_CHANGED"})
	if err != nil {
		t.Fatal(err)
	}
	up := &payoutUpstream{}
	logs := &syncBuf{}
	call, f := paymentEdge(t, up, 2, slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	member := f.tokenFor(t, "member-secret-id", "user", "wallet.view", "wallet.adjust")
	body := `{"sellerId":"seller-secret-id","amount":"918273645","reason":"ADJUSTMENT_REASON_DEBT_REPAID","idempotencyKey":"key-1","expectedBalance":"-564738291"}`

	for _, step := range []struct {
		err      error
		code     int
		contains string
	}{
		{nil, http.StatusOK, `"id":"adj-1"`},
		{refused.Err(), http.StatusBadRequest, "ADJUSTMENT_BALANCE_CHANGED"},
		{unavailable(), http.StatusServiceUnavailable, "service unavailable"},
	} {
		up.err = step.err
		if code, got := call(createAdjustmentPath, body, member); code != step.code || !strings.Contains(got, step.contains) {
			t.Fatalf("CreateAdjustment = %d %s, want %d with %s", code, got, step.code, step.contains)
		}
	}

	out := logs.String()
	if n := strings.Count(out, `"msg":"edge.request"`); n != 3 || strings.Count(out, `"method":"`+createAdjustmentPath+`","`) < 3 {
		t.Fatalf("edge.request lines = %d, want 3 with the method:\n%s", n, out)
	}
	for _, code := range []string{`"code":"ok"`, `"code":"failed_precondition"`, `"code":"unavailable"`} {
		if !strings.Contains(out, code) {
			t.Errorf("no line with %s:\n%s", code, out)
		}
	}
	for _, value := range []string{"918273645", "564738291", "seller-secret-id", "member-secret-id"} {
		if strings.Contains(out, value) {
			t.Errorf("log holds %s:\n%s", value, out)
		}
	}
}
