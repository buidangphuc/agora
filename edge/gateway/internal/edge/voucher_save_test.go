package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type saveUpstream struct {
	promotionv1.VoucherServiceClient
	calls []string
}

func (u *saveUpstream) record(ctx context.Context, method, voucherID string) {
	md, _ := metadata.FromOutgoingContext(ctx)
	u.calls = append(u.calls, method+" "+strings.Join(md.Get("x-principal-id"), ",")+" "+voucherID)
}

func (u *saveUpstream) SaveVoucher(ctx context.Context, in *promotionv1.SaveVoucherRequest, _ ...grpc.CallOption) (*promotionv1.SaveVoucherResponse, error) {
	u.record(ctx, "SaveVoucher", in.GetVoucherId())
	return &promotionv1.SaveVoucherResponse{Voucher: &promotionv1.Voucher{Id: in.GetVoucherId(), Saved: true}}, nil
}

func (u *saveUpstream) UnsaveVoucher(ctx context.Context, in *promotionv1.UnsaveVoucherRequest, _ ...grpc.CallOption) (*promotionv1.UnsaveVoucherResponse, error) {
	u.record(ctx, "UnsaveVoucher", in.GetVoucherId())
	return &promotionv1.UnsaveVoucherResponse{}, nil
}

func TestSavingAVoucherNeedsASessionAndNoScope(t *testing.T) {
	f := newCockpitFixture(t)
	up := &saveUpstream{}
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Voucher: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	call := func(method, token string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/platform.promotion.v1.VoucherService/"+method, strings.NewReader(`{"voucher_id":"v-1"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	for _, method := range []string{"SaveVoucher", "UnsaveVoucher"} {
		up.calls = nil
		if code, body := call(method, ""); code != http.StatusUnauthorized || len(up.calls) != 0 {
			t.Errorf("%s of a visitor = %d %s and %d upstream calls, want 401 and none", method, code, body, len(up.calls))
		}
		if code, body := call(method, f.token(t)); code != http.StatusOK {
			t.Errorf("%s of a buyer without a scope = %d %s, want 200", method, code, body)
		}
		if len(up.calls) != 1 || up.calls[0] != method+" user-1 v-1" {
			t.Errorf("%s reached promotion as %q, want one call of user-1 for v-1", method, up.calls)
		}
	}
}
