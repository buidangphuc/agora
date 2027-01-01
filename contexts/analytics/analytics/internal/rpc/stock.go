package rpc

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

const (
	defaultStockRows = 20
	maxStockRows     = 100
)

var stockViews = map[analyticsv1.StockReportView]query.StockView{
	analyticsv1.StockReportView_STOCK_REPORT_VIEW_UNSPECIFIED: query.StockViewUrgent,
	analyticsv1.StockReportView_STOCK_REPORT_VIEW_URGENT:      query.StockViewUrgent,
	analyticsv1.StockReportView_STOCK_REPORT_VIEW_UNSOLD:      query.StockViewUnsold,
}

var abcClasses = map[query.AbcClass]analyticsv1.AbcClass{
	query.AbcClassNone: analyticsv1.AbcClass_ABC_CLASS_UNSPECIFIED,
	query.AbcClassA:    analyticsv1.AbcClass_ABC_CLASS_A,
	query.AbcClassB:    analyticsv1.AbcClass_ABC_CLASS_B,
	query.AbcClassC:    analyticsv1.AbcClass_ABC_CLASS_C,
}

// GetStockReport returns the stock of each unit of a seller's published listings.
func (s *Handler) GetStockReport(ctx context.Context, req *analyticsv1.GetStockReportRequest) (*analyticsv1.GetStockReportResponse, error) {
	if err := requireSellerAccess(ctx, req.GetSellerId()); err != nil {
		return nil, err
	}
	sellerID := strings.TrimSpace(req.GetSellerId())
	if sellerID == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	limit := int(req.GetLimit())
	if limit == 0 {
		limit = defaultStockRows
	}
	if limit < 1 || limit > maxStockRows {
		return nil, status.Errorf(codes.InvalidArgument, "limit must be between 1 and %d", maxStockRows)
	}
	view, known := stockViews[req.GetView()]
	if !known {
		return nil, status.Error(codes.InvalidArgument, "view is unknown")
	}

	report, err := s.repo.StockReport(ctx, sellerID, s.now().UTC(), view, limit)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	resp := &analyticsv1.GetStockReportResponse{
		Rows:            make([]*analyticsv1.StockRow, 0, len(report.Rows)),
		UnitCount:       int32(report.Units),      //nolint:gosec // a seller has far fewer units than 2^31
		OutOfStockCount: int32(report.OutOfStock), //nolint:gosec // not more than the units
		UnsoldCount:     int32(report.Unsold),     //nolint:gosec // not more than the units
	}
	for _, r := range report.Rows {
		row := &analyticsv1.StockRow{
			ListingId:      r.ListingID,
			VariantId:      r.VariantID,
			Stock:          r.Stock,
			OutOfStockTime: durationpb.New(r.OutOfStock),
			KnownSince:     timestamppb.New(r.KnownSince),
			Units_30D:      r.Units30d,
			Revenue_30D:    r.Revenue30d,
			DaysOfCover:    r.DaysOfCover,
			AbcClass:       abcClasses[r.AbcClass],
			Unsold_30D:     r.Unsold30d,
		}
		if r.OutOfStockSince != nil {
			row.OutOfStockSince = timestamppb.New(*r.OutOfStockSince)
		}
		resp.Rows = append(resp.Rows, row)
	}
	return resp, nil
}
