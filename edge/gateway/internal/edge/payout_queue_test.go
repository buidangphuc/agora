package edge_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	listPayoutsPath   = "/platform.payment.v1.PaymentService/ListPayouts"
	resolvePayoutPath = "/platform.payment.v1.PaymentService/ResolvePayout"
	listPayoutsBody   = `{"status":"PAYOUT_STATUS_PENDING","page":{"cursor":"c-1"}}`
	resolvePayoutBody = `{"payoutId":"p-1","outcome":"PAYOUT_OUTCOME_FAILED","failure":"PAYOUT_FAILURE_ACCOUNT_CLOSED"}`
)

type payoutUpstream struct {
	paymentv1.PaymentServiceClient
	err            error
	lists, resolve atomic.Int64
	money          atomic.Int64
	principal      atomic.Value
	listed         atomic.Pointer[paymentv1.ListPayoutsRequest]
	resolved       atomic.Pointer[paymentv1.ResolvePayoutRequest]
	corrected      atomic.Pointer[paymentv1.CreateAdjustmentRequest]
	stated         atomic.Pointer[paymentv1.GetOrderStatementRequest]
	principalType  atomic.Value
}

func (p *payoutUpstream) note(ctx context.Context) {
	md, _ := metadata.FromOutgoingContext(ctx)
	p.principal.Store(strings.Join(md.Get("x-principal-id"), ","))
	p.principalType.Store(strings.Join(md.Get("x-principal-type"), ","))
}

func (p *payoutUpstream) ListPayouts(ctx context.Context, in *paymentv1.ListPayoutsRequest, _ ...grpc.CallOption) (*paymentv1.ListPayoutsResponse, error) {
	p.lists.Add(1)
	p.note(ctx)
	p.listed.Store(in)
	if p.err != nil {
		return nil, p.err
	}
	return &paymentv1.ListPayoutsResponse{Rows: []*paymentv1.PayoutQueueRow{{Payout: &paymentv1.PayoutRequest{Id: "p-1"}, SellerBalance: -5}}}, nil
}

func (p *payoutUpstream) ResolvePayout(ctx context.Context, in *paymentv1.ResolvePayoutRequest, _ ...grpc.CallOption) (*paymentv1.ResolvePayoutResponse, error) {
	p.resolve.Add(1)
	p.note(ctx)
	p.resolved.Store(in)
	if p.err != nil {
		return nil, p.err
	}
	return &paymentv1.ResolvePayoutResponse{Payout: &paymentv1.PayoutRequest{Id: in.GetPayoutId(), Status: paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED}}, nil
}

func payoutEdge(t *testing.T, up *payoutUpstream, retryMax int) (func(path, body, auth string) (int, string), *cockpitFixture) {
	t.Helper()
	return paymentEdge(t, up, retryMax, slog.New(slog.DiscardHandler))
}

func paymentEdge(t *testing.T, up *payoutUpstream, retryMax int, logger *slog.Logger) (func(path, body, auth string) (int, string), *cockpitFixture) {
	t.Helper()
	f := newCockpitFixture(t)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "kid-1",
			"n": b64(f.key.N.Bytes()), "e": b64(big.NewInt(int64(f.key.PublicKey.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	e := edge.NewEdge(token.NewVerifier(jwks.URL, time.Minute), []string{"listing.read"}, time.Second, retryMax, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Payment: up}, e, nil, edge.CockpitConfig{}, logger))
	t.Cleanup(srv.Close)
	return func(path, body, auth string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}, f
}

func TestPayoutQueueNeedsTheAdminScope(t *testing.T) {
	up := &payoutUpstream{}
	call, f := payoutEdge(t, up, 0)
	seller := f.token(t, "listing.read", "listing.write", "payment:write")
	for path, body := range map[string]string{listPayoutsPath: listPayoutsBody, resolvePayoutPath: resolvePayoutBody} {
		if code, got := call(path, body, ""); code != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d %s, want 401", path, code, got)
		}
		if code, got := call(path, body, seller); code != http.StatusForbidden {
			t.Errorf("seller %s = %d %s, want 403", path, code, got)
		}
	}
	if n := up.lists.Load() + up.resolve.Load(); n != 0 {
		t.Fatalf("payment received %d calls, want 0", n)
	}
}

func TestPayoutQueueForwardsTheAdminPrincipal(t *testing.T) {
	up := &payoutUpstream{}
	call, f := payoutEdge(t, up, 0)
	admin := f.token(t, "payout.view", "payout.decide")

	code, body := call(listPayoutsPath, listPayoutsBody, admin)
	if code != http.StatusOK || !strings.Contains(body, `"sellerBalance":"-5"`) {
		t.Fatalf("admin ListPayouts = %d %s, want 200 with the row of payment", code, body)
	}
	if in := up.listed.Load(); in.GetStatus() != paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING || in.GetPage().GetCursor() != "c-1" || up.principal.Load() != "user-1" {
		t.Fatalf("payment got %v from %v, want the request of user-1 unchanged", in, up.principal.Load())
	}

	code, body = call(resolvePayoutPath, resolvePayoutBody, admin)
	if code != http.StatusOK || !strings.Contains(body, "PAYOUT_STATUS_FAILED") {
		t.Fatalf("admin ResolvePayout = %d %s, want 200 with the resolved payout", code, body)
	}
	if in := up.resolved.Load(); in.GetPayoutId() != "p-1" || in.GetOutcome() != paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED || in.GetFailure() != paymentv1.PayoutFailure_PAYOUT_FAILURE_ACCOUNT_CLOSED || up.principal.Load() != "user-1" {
		t.Fatalf("payment got %v from %v, want the request of user-1 unchanged", in, up.principal.Load())
	}
}

func TestResolvePayoutIsNotRetried(t *testing.T) {
	up := &payoutUpstream{err: unavailable()}
	call, f := payoutEdge(t, up, 2)
	admin := f.token(t, "payout.view", "payout.decide")
	if code, body := call(resolvePayoutPath, resolvePayoutBody, admin); code != http.StatusServiceUnavailable {
		t.Fatalf("ResolvePayout = %d %s, want 503", code, body)
	}
	if n := up.resolve.Load(); n != 1 {
		t.Fatalf("ResolvePayout reached payment %d times, want 1", n)
	}
	if code, body := call(listPayoutsPath, listPayoutsBody, admin); code != http.StatusServiceUnavailable {
		t.Fatalf("ListPayouts = %d %s, want 503", code, body)
	}
	if n := up.lists.Load(); n != 3 {
		t.Fatalf("ListPayouts reached payment %d times, want 3 (a read is retried)", n)
	}
}
