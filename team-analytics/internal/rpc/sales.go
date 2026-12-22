package rpc

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	analyticsv1 "github.com/buidangphuc/team-analytics/generated/platform/analytics/v1"
)

// defaultTopSKULimit caps top-SKU rows when a caller does not (the RPC has no
// limit field yet) — a sensible dashboard default.
const defaultTopSKULimit = 10

// GetSellerFunnel returns impression→view→add→order counts for a seller.
func (s *Handler) GetSellerFunnel(ctx context.Context, req *analyticsv1.GetSellerFunnelRequest) (*analyticsv1.GetSellerFunnelResponse, error) {
	if err := requireSellerAccess(ctx, req.GetSellerId()); err != nil {
		return nil, err
	}
	sellerID := strings.TrimSpace(req.GetSellerId())
	if sellerID == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	from, to := window(req.GetFrom(), req.GetTo())

	f, err := s.repo.SellerFunnel(ctx, sellerID, from, to)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return &analyticsv1.GetSellerFunnelResponse{
		Impressions:    f.Impressions,
		Views:          f.Views,
		Adds:           f.Adds,
		Orders:         f.Orders,
		BeginCheckouts: f.BeginCheckouts,
		Purchases:      f.Purchases,
	}, nil
}

// GetRevenueBreakdown returns per-day revenue and the top SKUs for a seller.
func (s *Handler) GetRevenueBreakdown(ctx context.Context, req *analyticsv1.GetRevenueBreakdownRequest) (*analyticsv1.GetRevenueBreakdownResponse, error) {
	if err := requireSellerAccess(ctx, req.GetSellerId()); err != nil {
		return nil, err
	}
	sellerID := strings.TrimSpace(req.GetSellerId())
	if sellerID == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	from, to := window(req.GetFrom(), req.GetTo())

	b, err := s.repo.RevenueBreakdown(ctx, sellerID, from, to, defaultTopSKULimit)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	resp := &analyticsv1.GetRevenueBreakdownResponse{
		Days:    make([]*analyticsv1.DayRevenue, 0, len(b.Days)),
		TopSkus: make([]*analyticsv1.TopSku, 0, len(b.TopSkus)),
	}
	for _, d := range b.Days {
		resp.Days = append(resp.Days, &analyticsv1.DayRevenue{
			Day:        d.Day,
			Revenue:    d.Revenue,
			OrderCount: d.OrderCount,
		})
	}
	for _, sku := range b.TopSkus {
		resp.TopSkus = append(resp.TopSkus, &analyticsv1.TopSku{
			Sku:       sku.SKU,
			ListingId: sku.ListingID,
			Revenue:   sku.Revenue,
			UnitsSold: sku.UnitsSold,
		})
	}
	return resp, nil
}

// GetPlatformOrderSummary returns the platform-wide distinct paid-order count and
// GMV over the trailing window (default 24h). Admin only.
func (s *Handler) GetPlatformOrderSummary(ctx context.Context, req *analyticsv1.GetPlatformOrderSummaryRequest) (*analyticsv1.GetPlatformOrderSummaryResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	win := defaultOrderWindow
	if d := req.GetWindow(); d != nil && d.AsDuration() > 0 {
		win = d.AsDuration()
	}
	sum, err := s.repo.PlatformOrderSummary(ctx, time.Now().UTC().Add(-win))
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return &analyticsv1.GetPlatformOrderSummaryResponse{OrderCount: sum.OrderCount, Gmv: sum.GMV}, nil
}

// ListRecentOrders returns the latest paid orders, newest first. Admin only; no
// buyer PII is read or returned.
func (s *Handler) ListRecentOrders(ctx context.Context, req *analyticsv1.ListRecentOrdersRequest) (*analyticsv1.ListRecentOrdersResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
	if limit <= 0 || limit > maxRecentOrders {
		limit = defaultRecentOrders
	}
	orders, err := s.repo.RecentOrders(ctx, limit)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	resp := &analyticsv1.ListRecentOrdersResponse{Orders: make([]*analyticsv1.RecentOrder, 0, len(orders))}
	for _, o := range orders {
		resp.Orders = append(resp.Orders, &analyticsv1.RecentOrder{
			OrderId:  o.OrderID,
			SellerId: o.SellerID,
			Total:    o.Total,
			PaidAt:   timestamppb.New(o.PaidAt),
		})
	}
	return resp, nil
}
