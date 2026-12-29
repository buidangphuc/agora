package edge_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/grpc"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	listRefundsPath   = "/platform.payment.v1.PaymentService/ListProviderRefunds"
	resolveRefundPath = "/platform.payment.v1.PaymentService/ResolveProviderRefund"
)

func (p *payoutUpstream) ListProviderRefunds(ctx context.Context, _ *paymentv1.ListProviderRefundsRequest, _ ...grpc.CallOption) (*paymentv1.ListProviderRefundsResponse, error) {
	p.lists.Add(1)
	p.note(ctx)
	return &paymentv1.ListProviderRefundsResponse{Refunds: []*paymentv1.ProviderRefund{{Id: "r-1", Amount: 5000}}}, p.err
}

func (p *payoutUpstream) ResolveProviderRefund(ctx context.Context, in *paymentv1.ResolveProviderRefundRequest, _ ...grpc.CallOption) (*paymentv1.ResolveProviderRefundResponse, error) {
	p.resolve.Add(1)
	p.note(ctx)
	return &paymentv1.ResolveProviderRefundResponse{Refund: &paymentv1.ProviderRefund{Id: in.GetId()}}, p.err
}

func TestProviderRefundsNeedTheAdminScope(t *testing.T) {
	up := &payoutUpstream{}
	call, f := payoutEdge(t, up, 0)
	for _, path := range []string{listRefundsPath, resolveRefundPath} {
		if code, body := call(path, `{}`, ""); code != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d %s, want 401", path, code, body)
		}
		if code, body := call(path, `{}`, f.token(t, "listing.write", "payment:write")); code != http.StatusForbidden {
			t.Errorf("seller %s = %d %s, want 403", path, code, body)
		}
	}
	if n := up.lists.Load() + up.resolve.Load(); n != 0 {
		t.Fatalf("payment received %d calls, want 0", n)
	}
	admin := f.token(t, "refund.view", "refund.decide")
	if code, body := call(listRefundsPath, `{}`, admin); code != http.StatusOK || !strings.Contains(body, `"r-1"`) {
		t.Fatalf("admin list = %d %s", code, body)
	}
	if code, body := call(resolveRefundPath, `{"id":"r-1","resolution":"PROVIDER_REFUND_RESOLUTION_RETRY"}`, admin); code != http.StatusOK || !strings.Contains(body, `"r-1"`) || up.principal.Load() != "user-1" {
		t.Fatalf("admin resolve = %d %s as %v", code, body, up.principal.Load())
	}
}

func TestARefundDecisionIsNotRetried(t *testing.T) {
	up := &payoutUpstream{err: unavailable()}
	call, f := payoutEdge(t, up, 2)
	if code, body := call(resolveRefundPath, `{"id":"r-1"}`, f.token(t, "refund.decide")); code != http.StatusServiceUnavailable {
		t.Fatalf("got %d %s, want 503", code, body)
	}
	if n := up.resolve.Load(); n != 1 {
		t.Fatalf("the decision reached payment %d times, want 1", n)
	}
}
