package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type settlementPayment struct {
	paymentv1.PaymentServiceClient
	feeCalls atomic.Int64
}

func (s *settlementPayment) ChargeSellerFee(context.Context, *paymentv1.ChargeSellerFeeRequest, ...grpc.CallOption) (*paymentv1.ChargeSellerFeeResponse, error) {
	s.feeCalls.Add(1)
	return &paymentv1.ChargeSellerFeeResponse{}, nil
}

// Scenario: A client cannot set or forge a commission
func TestChargeSellerFeeIsNotRoutedAtTheGateway(t *testing.T) {
	f := newCockpitFixture(t)
	pay := &settlementPayment{}
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Payment: pay}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	for _, auth := range []string{"", "Bearer " + f.token(t, "seller"), "Bearer " + f.token(t, "admin")} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/platform.payment.v1.PaymentService/ChargeSellerFee", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("ChargeSellerFee (authenticated=%v) = %d %s, want 404 not routed", auth != "", res.StatusCode, b)
		}
	}
	if n := pay.feeCalls.Load(); n != 0 {
		t.Fatalf("payment upstream received %d ChargeSellerFee calls, want 0", n)
	}
}
