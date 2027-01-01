package edge

import (
	"context"
	"errors"
	"io"
	"net/http"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1/paymentv1connect"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"
)

const (
	paymentCallbackRoute    = "/api/payments/callback/{provider}"
	maxPaymentCallbackBytes = 64 << 10
	callbackPrincipal       = "service-gateway"
	callbackScope           = "payment.callback"
)

var callbackHeadersNotForwarded = map[string]bool{
	"Authorization": true, "Cookie": true, "Connection": true, "Forwarded": true, "Proxy-Authorization": true,
}

type PaymentForwarder struct {
	paymentv1connect.UnimplementedPaymentServiceHandler
	client paymentv1.PaymentServiceClient
	edge   *Edge
}

func NewPaymentForwarder(client paymentv1.PaymentServiceClient, edge *Edge) *PaymentForwarder {
	return &PaymentForwarder{client: client, edge: edge}
}

func (f *PaymentForwarder) CreatePayment(
	ctx context.Context,
	req *connect.Request[paymentv1.CreatePaymentRequest],
) (*connect.Response[paymentv1.CreatePaymentResponse], error) {
	var out *paymentv1.CreatePaymentResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreatePayment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) GetPayment(
	ctx context.Context,
	req *connect.Request[paymentv1.GetPaymentRequest],
) (*connect.Response[paymentv1.GetPaymentResponse], error) {
	var out *paymentv1.GetPaymentResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetPayment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ProcessMockPayment(
	ctx context.Context,
	req *connect.Request[paymentv1.ProcessMockPaymentRequest],
) (*connect.Response[paymentv1.ProcessMockPaymentResponse], error) {
	var out *paymentv1.ProcessMockPaymentResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ProcessMockPayment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Seller Wallet & Bank Payouts ──

func (f *PaymentForwarder) GetSellerWallet(
	ctx context.Context,
	req *connect.Request[paymentv1.GetSellerWalletRequest],
) (*connect.Response[paymentv1.GetSellerWalletResponse], error) {
	var out *paymentv1.GetSellerWalletResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetSellerWallet(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) RequestPayout(
	ctx context.Context,
	req *connect.Request[paymentv1.RequestPayoutRequest],
) (*connect.Response[paymentv1.RequestPayoutResponse], error) {
	var out *paymentv1.RequestPayoutResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RequestPayout(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListPayoutHistory(
	ctx context.Context,
	req *connect.Request[paymentv1.ListPayoutHistoryRequest],
) (*connect.Response[paymentv1.ListPayoutHistoryResponse], error) {
	var out *paymentv1.ListPayoutHistoryResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListPayoutHistory(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListPayouts(
	ctx context.Context,
	req *connect.Request[paymentv1.ListPayoutsRequest],
) (*connect.Response[paymentv1.ListPayoutsResponse], error) {
	var out *paymentv1.ListPayoutsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListPayouts(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ResolvePayout(
	ctx context.Context,
	req *connect.Request[paymentv1.ResolvePayoutRequest],
) (*connect.Response[paymentv1.ResolvePayoutResponse], error) {
	var out *paymentv1.ResolvePayoutResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResolvePayout(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Wallet & Ledger ──

func (f *PaymentForwarder) GetWalletBalance(
	ctx context.Context,
	req *connect.Request[paymentv1.GetWalletBalanceRequest],
) (*connect.Response[paymentv1.GetWalletBalanceResponse], error) {
	var out *paymentv1.GetWalletBalanceResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetWalletBalance(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListLedgerEntries(
	ctx context.Context,
	req *connect.Request[paymentv1.ListLedgerEntriesRequest],
) (*connect.Response[paymentv1.ListLedgerEntriesResponse], error) {
	var out *paymentv1.ListLedgerEntriesResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListLedgerEntries(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) GetOrderSettlement(
	ctx context.Context,
	req *connect.Request[paymentv1.GetOrderSettlementRequest],
) (*connect.Response[paymentv1.GetOrderSettlementResponse], error) {
	if p, ok := principalFrom(ctx); !ok || p.unidentified() {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *paymentv1.GetOrderSettlementResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetOrderSettlement(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListPaymentMethods(
	ctx context.Context,
	req *connect.Request[paymentv1.ListPaymentMethodsRequest],
) (*connect.Response[paymentv1.ListPaymentMethodsResponse], error) {
	var out *paymentv1.ListPaymentMethodsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListPaymentMethods(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) StartPayment(
	ctx context.Context,
	req *connect.Request[paymentv1.StartPaymentRequest],
) (*connect.Response[paymentv1.StartPaymentResponse], error) {
	var out *paymentv1.StartPaymentResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.StartPayment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) GetPaymentAttempt(
	ctx context.Context,
	req *connect.Request[paymentv1.GetPaymentAttemptRequest],
) (*connect.Response[paymentv1.GetPaymentAttemptResponse], error) {
	var out *paymentv1.GetPaymentAttemptResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetPaymentAttempt(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) CompleteMockPayment(
	ctx context.Context,
	req *connect.Request[paymentv1.CompleteMockPaymentRequest],
) (*connect.Response[paymentv1.CompleteMockPaymentResponse], error) {
	var out *paymentv1.CompleteMockPaymentResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CompleteMockPayment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListProviderRefunds(
	ctx context.Context,
	req *connect.Request[paymentv1.ListProviderRefundsRequest],
) (*connect.Response[paymentv1.ListProviderRefundsResponse], error) {
	var out *paymentv1.ListProviderRefundsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListProviderRefunds(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ResolveProviderRefund(
	ctx context.Context,
	req *connect.Request[paymentv1.ResolveProviderRefundRequest],
) (*connect.Response[paymentv1.ResolveProviderRefundResponse], error) {
	var out *paymentv1.ResolveProviderRefundResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResolveProviderRefund(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func HandlePaymentCallback(e *Edge, client paymentv1.PaymentServiceClient) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPaymentCallbackBytes))
		if err != nil {
			code := http.StatusBadRequest
			if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
				code = http.StatusRequestEntityTooLarge
			}
			http.Error(w, http.StatusText(code), code)
			return
		}
		req := &paymentv1.HandleProviderCallbackRequest{
			Provider: r.PathValue("provider"), HttpMethod: r.Method, RawQuery: r.URL.RawQuery, Body: body,
		}
		for name, values := range r.Header {
			if !callbackHeadersNotForwarded[name] {
				req.Headers = append(req.Headers, &paymentv1.ProviderCallbackHeader{Name: name, Values: values})
			}
		}
		ctx := metadata.NewOutgoingContext(r.Context(), metadata.Pairs(
			auth.MDPrincipalID, callbackPrincipal,
			auth.MDPrincipalType, string(auth.TypeService),
			auth.MDPrincipalScopes, callbackScope,
			reqctx.MetadataRequestID, requestIDFrom(r.Context()),
		))
		var out *paymentv1.HandleProviderCallbackResponse
		err = e.callWrite(ctx, func(c context.Context) error {
			var callErr error
			out, callErr = client.HandleProviderCallback(c, req)
			return callErr
		})
		if err != nil {
			code := http.StatusServiceUnavailable
			if status.Code(err) == codes.NotFound {
				code = http.StatusNotFound
			}
			http.Error(w, http.StatusText(code), code)
			return
		}
		if ct := out.GetContentType(); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		code := int(out.GetHttpStatus())
		if code < 200 || code > 599 {
			code = http.StatusBadGateway
		}
		w.WriteHeader(code)
		_, _ = w.Write(out.GetBody())
	})
}

func (f *PaymentForwarder) CreateAdjustment(
	ctx context.Context,
	req *connect.Request[paymentv1.CreateAdjustmentRequest],
) (*connect.Response[paymentv1.CreateAdjustmentResponse], error) {
	var out *paymentv1.CreateAdjustmentResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateAdjustment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListAdjustments(
	ctx context.Context,
	req *connect.Request[paymentv1.ListAdjustmentsRequest],
) (*connect.Response[paymentv1.ListAdjustmentsResponse], error) {
	var out *paymentv1.ListAdjustmentsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListAdjustments(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListReconciliationItems(
	ctx context.Context,
	req *connect.Request[paymentv1.ListReconciliationItemsRequest],
) (*connect.Response[paymentv1.ListReconciliationItemsResponse], error) {
	var out *paymentv1.ListReconciliationItemsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListReconciliationItems(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) ListSellerDebts(
	ctx context.Context,
	req *connect.Request[paymentv1.ListSellerDebtsRequest],
) (*connect.Response[paymentv1.ListSellerDebtsResponse], error) {
	var out *paymentv1.ListSellerDebtsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListSellerDebts(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *PaymentForwarder) GetOrderStatement(
	ctx context.Context,
	req *connect.Request[paymentv1.GetOrderStatementRequest],
) (*connect.Response[paymentv1.GetOrderStatementResponse], error) {
	var out *paymentv1.GetOrderStatementResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetOrderStatement(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
