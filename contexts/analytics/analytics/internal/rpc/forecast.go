package rpc

import (
	"context"
	"regexp"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/forecaststore"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

const (
	defaultForecastHorizon = 14
	maxForecastHorizon     = 28
	defaultServiceLevel    = 0.95
	minServiceLevel        = 0.90
)

var forecastIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// GetDemandForecast serves probabilistic daily demand forecasts and restock points.
func (s *Handler) GetDemandForecast(ctx context.Context, req *analyticsv1.GetDemandForecastRequest) (*analyticsv1.GetDemandForecastResponse, error) {
	if err := requireSellerAccess(ctx, req.GetSellerId()); err != nil {
		return nil, err
	}
	sellerID := strings.TrimSpace(req.GetSellerId())
	if !forecastIDPattern.MatchString(sellerID) {
		return nil, status.Error(codes.InvalidArgument, "seller_id is invalid")
	}
	listingID := strings.TrimSpace(req.GetListingId())
	if !forecastIDPattern.MatchString(listingID) {
		return nil, status.Error(codes.InvalidArgument, "listing_id is invalid")
	}
	horizon := int(req.GetHorizonDays())
	if horizon <= 0 {
		horizon = defaultForecastHorizon
	}
	if horizon > maxForecastHorizon {
		horizon = maxForecastHorizon
	}
	serviceLevel := req.GetServiceLevel()
	if serviceLevel == 0 {
		serviceLevel = defaultServiceLevel
	}
	if !(serviceLevel >= minServiceLevel) {
		return nil, status.Error(codes.InvalidArgument, "service_level must be at least 0.90")
	}

	if s.forecasts == nil {
		return nil, status.Error(codes.Unavailable, "forecast store is not configured")
	}
	stored, found, err := s.forecasts.Get(ctx, sellerID, listingID)
	if err != nil {
		s.logger.WarnContext(ctx, "forecast store read failed", "error", err)
		return nil, status.Error(codes.Unavailable, "forecast store unavailable")
	}
	if !found {
		return &analyticsv1.GetDemandForecastResponse{SellerId: sellerID, ListingId: listingID, IsColdStart: true}, nil
	}
	res := struct {
		ModelVersion  string
		IsColdStart   bool
		DailyForecast []forecaststore.Point
	}{stored.ModelVersion, stored.IsColdStart, stored.Points}
	if len(res.DailyForecast) > horizon {
		res.DailyForecast = res.DailyForecast[:horizon]
	}

	leadTime := int(req.GetLeadTimeDays())
	if leadTime <= 0 {
		leadTime = 3
	}
	z := 1.28
	if serviceLevel >= 0.99 {
		z = 2.33
	} else if serviceLevel >= 0.95 {
		z = 1.65
	}

	var leadDemandP50 float64
	var sumSpread float64
	nDays := len(stored.Points)
	for i := 0; i < leadTime && i < nDays; i++ {
		leadDemandP50 += stored.Points[i].P50
		sumSpread += (stored.Points[i].P90 - stored.Points[i].P50)
	}
	avgSpread := 1.0
	if leadTime > 0 && nDays > 0 {
		effectiveCount := float64(leadTime)
		if float64(nDays) < effectiveCount {
			effectiveCount = float64(nDays)
		}
		avgSpread = sumSpread / effectiveCount
	}
	safetyStock := z * avgSpread
	reorderPoint := leadDemandP50 + safetyStock

	resp := &analyticsv1.GetDemandForecastResponse{
		SellerId:              sellerID,
		ListingId:             listingID,
		ModelVersion:          res.ModelVersion,
		IsColdStart:           res.IsColdStart,
		SuggestedReorderPoint: reorderPoint,
		SafetyStock:           safetyStock,
		DailyForecasts:        make([]*analyticsv1.DailyForecast, 0, len(res.DailyForecast)),
		GeneratedAt:           timestamppb.New(stored.GeneratedAt),
	}

	for _, pt := range res.DailyForecast {
		resp.DailyForecasts = append(resp.DailyForecasts, &analyticsv1.DailyForecast{
			Date: pt.Date,
			P10:  pt.P10,
			P50:  pt.P50,
			P90:  pt.P90,
		})
	}

	return resp, nil
}
