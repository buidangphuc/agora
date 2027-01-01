package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func TestSellerRPCAccess(t *testing.T) {
	fc := startFakeRedis(t)
	fc.set("fc:v1:seller:seller-1:lst-a", fcPayload("seasonal_naive_v1", false, fcPoints(14, 1, 3, 5)))
	svc := mustHandler(newRepo())
	fsvc := mustHandler(newRepo(), rpc.WithForecastStore(fc.store(t)))
	calls := map[string]func(ctx context.Context, seller string) error{
		"funnel": func(ctx context.Context, s string) error {
			_, err := svc.GetSellerFunnel(ctx, &analyticsv1.GetSellerFunnelRequest{SellerId: s})
			return err
		},
		"revenue": func(ctx context.Context, s string) error {
			_, err := svc.GetRevenueBreakdown(ctx, &analyticsv1.GetRevenueBreakdownRequest{SellerId: s})
			return err
		},
		"forecast": func(ctx context.Context, s string) error {
			_, err := fsvc.GetDemandForecast(ctx, &analyticsv1.GetDemandForecastRequest{SellerId: s, ListingId: "lst-a"})
			return err
		},
		"stock": func(ctx context.Context, s string) error {
			_, err := svc.GetStockReport(ctx, &analyticsv1.GetStockReportRequest{SellerId: s})
			return err
		},
	}
	cases := []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"owner", asPrincipal("seller-1", "user", "seller"), codes.OK},
		{"other seller", asPrincipal("seller-2", "user", "seller"), codes.PermissionDenied},
		{"no principal", context.Background(), codes.Unauthenticated},
		{"anonymous principal", asPrincipal("anonymous", "anonymous", "catalog.read"), codes.Unauthenticated},
		{"admin", asPrincipal("admin-1", "user", "insight.view,seller"), codes.OK},
		{"service without admin", asPrincipal("svc-x", "service", "order.read"), codes.PermissionDenied},
		{"service id equal to seller is not ownership", asPrincipal("seller-1", "service", ""), codes.PermissionDenied},
	}
	for rpc, call := range calls {
		for _, c := range cases {
			if got := status.Code(call(c.ctx, "seller-1")); got != c.want {
				t.Errorf("%s/%s: code = %v, want %v", rpc, c.name, got, c.want)
			}
		}
	}
}

func TestSellerRPCAccess_DeniedBeforeValidation(t *testing.T) {
	repo := &spyRepo{}
	svc := mustHandler(repo)
	_, err := svc.GetSellerFunnel(asPrincipal("seller-2", "user", ""), &analyticsv1.GetSellerFunnelRequest{})
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("code = %v, want PermissionDenied before validation", status.Code(err))
	}
	_, err = svc.GetStockReport(asPrincipal("seller-2", "user", ""), &analyticsv1.GetStockReportRequest{SellerId: "seller-1", Limit: 101})
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("stock: code = %v, want PermissionDenied before validation", status.Code(err))
	}
	if repo.calls != 0 {
		t.Errorf("repository called %d times, want 0", repo.calls)
	}
}
