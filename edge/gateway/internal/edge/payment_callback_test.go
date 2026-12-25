package edge_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type callbackUpstream struct {
	paymentv1.PaymentServiceClient
	mu   sync.Mutex
	got  []*paymentv1.HandleProviderCallbackRequest
	meta metadata.MD
	err  error
}

func (c *callbackUpstream) HandleProviderCallback(ctx context.Context, in *paymentv1.HandleProviderCallbackRequest, _ ...grpc.CallOption) (*paymentv1.HandleProviderCallbackResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.got = append(c.got, in)
	c.meta, _ = metadata.FromOutgoingContext(ctx)
	if c.err != nil {
		return nil, c.err
	}
	return &paymentv1.HandleProviderCallbackResponse{HttpStatus: 400, ContentType: "application/json", Body: []byte(`{"result":"rejected"}`)}, nil
}

func (c *callbackUpstream) calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.got)
}

func callbackEdge(t *testing.T, up *callbackUpstream, logs io.Writer, limit func(*edge.Edge) *edge.Edge) string {
	t.Helper()
	_, verifier := jwksVerifier(t)
	e := edge.NewEdge(verifier, []string{"listing.read"}, time.Second, 0, 1000, 1000)
	if limit != nil {
		e = limit(e)
	}
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Payment: up}, e, nil, edge.CockpitConfig{}, slog.New(slog.NewJSONHandler(logs, nil))))
	t.Cleanup(srv.Close)
	return srv.URL + "/api/payments/callback/"
}

func sendCallback(t *testing.T, method, url, body string, header map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestAProviderCallbackReachesPaymentAsItCame(t *testing.T) {
	var logs bytes.Buffer
	up := &callbackUpstream{}
	base := callbackEdge(t, up, &logs, nil)
	res, body := sendCallback(t, http.MethodPost, base+"mock?txn_id=T%2D1&signature=query-secret", "body-secret", map[string]string{
		"X-Provider-Signature": "header-secret", "Cookie": "session=buyer", "Authorization": "Bearer buyer",
		"X-Principal-Type": "user", "X-Principal-Scopes": "admin",
	})
	if res.StatusCode != 400 || body != `{"result":"rejected"}` || res.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("answered %d %q, want the answer that payment built", res.StatusCode, body)
	}
	got := up.got[0]
	if got.GetProvider() != "mock" || got.GetHttpMethod() != "POST" || got.GetRawQuery() != "txn_id=T%2D1&signature=query-secret" || string(got.GetBody()) != "body-secret" {
		t.Fatalf("payment received %v, want the raw request", got)
	}
	headers := map[string]string{}
	for _, h := range got.GetHeaders() {
		headers[h.GetName()] = strings.Join(h.GetValues(), ",")
	}
	if headers["X-Provider-Signature"] != "header-secret" || headers["Cookie"] != "" || headers["Authorization"] != "" {
		t.Fatalf("payment received the headers %v", headers)
	}
	if id, kind, scopes := up.meta.Get("x-principal-id"), up.meta.Get("x-principal-type"), up.meta.Get("x-principal-scopes"); len(id) != 1 || id[0] != "service-gateway" || kind[0] != "service" || scopes[0] != "payment.callback" {
		t.Fatalf("principal %v %v %v, want the gateway service with payment.callback", id, kind, scopes)
	}
	if !strings.Contains(logs.String(), "/api/payments/callback/{provider}") || strings.Contains(logs.String(), "secret") || strings.Contains(logs.String(), "txn_id") {
		t.Fatalf("log line %s: want the route without the query, the headers and the body", logs.String())
	}
	if res, _ := sendCallback(t, http.MethodGet, base+"mock?a=b", "", nil); res.StatusCode != 400 || up.calls() != 2 {
		t.Fatalf("GET answered %d after %d calls", res.StatusCode, up.calls())
	}
}

func TestAProviderCallbackFailsClosed(t *testing.T) {
	up := &callbackUpstream{}
	base := callbackEdge(t, up, io.Discard, nil)
	if res, _ := sendCallback(t, http.MethodPost, base+"mock", strings.Repeat("x", 64<<10+1), nil); res.StatusCode != http.StatusRequestEntityTooLarge || up.calls() != 0 {
		t.Errorf("an oversized body answered %d after %d calls, want 413 and none", res.StatusCode, up.calls())
	}
	if res, _ := sendCallback(t, http.MethodPut, base+"mock", "", nil); res.StatusCode == http.StatusOK || up.calls() != 0 {
		t.Errorf("PUT answered %d after %d calls", res.StatusCode, up.calls())
	}
	for err, want := range map[error]int{
		status.Error(codes.NotFound, "unknown payment provider"):    404,
		status.Error(codes.Unavailable, "dial tcp 10.0.0.1"):        503,
		status.Error(codes.Internal, "pq: password authentication"): 503,
	} {
		up.err = err
		if res, body := sendCallback(t, http.MethodGet, base+"momo", "", nil); res.StatusCode != want || strings.Contains(body, "10.0.0.1") || strings.Contains(body, "pq:") {
			t.Errorf("%v answered %d %q, want %d without the cause", err, res.StatusCode, body, want)
		}
	}
}

func TestProviderCallbacksHaveTheirOwnLimit(t *testing.T) {
	up := &callbackUpstream{}
	base := callbackEdge(t, up, io.Discard, func(e *edge.Edge) *edge.Edge { return e.WithCallbackLimit(0.001, 2) })
	var last int
	for range 3 {
		res, _ := sendCallback(t, http.MethodGet, base+"mock", "", nil)
		last = res.StatusCode
	}
	if last != http.StatusTooManyRequests || up.calls() != 2 {
		t.Fatalf("the third call answered %d after %d calls, want 429 after 2", last, up.calls())
	}
	if res, _ := sendCallback(t, http.MethodGet, strings.TrimSuffix(base, "payments/callback/")+"session/principal", "", nil); res.StatusCode == http.StatusTooManyRequests {
		t.Fatal("callbacks used up the limit of the other routes")
	}
}
