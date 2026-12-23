package rpc

import (
	"context"
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

// GetRecommendationPerformance reports clicks and attributed conversions per
// (placement, model_version) over a trailing window (1 to 168 hours, default
// 24), plus each placement's share of impressions served by the fallback.
// Admin only (recsys-online-evaluation).
func (s *Handler) GetRecommendationPerformance(ctx context.Context, req *analyticsv1.GetRecommendationPerformanceRequest) (*analyticsv1.GetRecommendationPerformanceResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	hours := req.GetWindowHours()
	if hours == 0 {
		// Seven days, not the quality report's 24 h: conversion_rate counts only clicks whose
		// attribution window has closed, so a default no longer than that window reads 0.
		hours = defaultPerformanceWindowHours
	}
	if hours > maxQualityWindowHours {
		return nil, status.Errorf(codes.InvalidArgument, "window_hours must be between 1 and %d", maxQualityWindowHours)
	}
	pr, ok := s.repo.(query.PerformanceRepository)
	if !ok {
		return nil, s.fail(ctx, query.ErrUnsupported)
	}
	now := s.now().UTC()
	data, err := pr.RecommendationPerformance(ctx, now.Add(-time.Duration(hours)*time.Hour), now, s.attributionHours)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	resp := &analyticsv1.GetRecommendationPerformanceResponse{
		Rows:                   make([]*analyticsv1.RecommendationPerformanceRow, 0, len(data)),
		Fallback:               []*analyticsv1.PlacementFallbackShare{},
		WindowHours:            hours,
		AttributionWindowHours: uint32(s.attributionHours), //nolint:gosec // bounded config value
	}
	var order []string
	total, fallback := map[string]int64{}, map[string]int64{}
	for _, d := range data {
		row := &analyticsv1.RecommendationPerformanceRow{
			PlacementId:     d.PlacementID,
			ModelVersion:    d.ModelVersion,
			Impressions:     d.Impressions,
			ItemImpressions: d.ItemImpressions,
			Clicks:          d.Clicks,
			AddToCarts:      d.AddToCarts,
			Purchases:       d.Purchases,
		}
		if d.ItemImpressions > 0 {
			row.Ctr = float64(d.Clicks) / float64(d.ItemImpressions)
		}
		// Only clicks whose attribution window had closed can have converted fully
		// (recs-attribution-hardening D3); open ones would bias the rate down.
		if d.MatureClicks > 0 {
			row.ConversionRate = float64(d.MaturePurchases) / float64(d.MatureClicks)
		}
		resp.Rows = append(resp.Rows, row)
		if _, seen := total[d.PlacementID]; !seen {
			order = append(order, d.PlacementID)
		}
		total[d.PlacementID] += d.Impressions
		if d.ModelVersion == query.FallbackModelVersion {
			fallback[d.PlacementID] += d.Impressions
		}
	}
	sort.Strings(order)
	for _, p := range order {
		share := 0.0
		if total[p] > 0 {
			share = float64(fallback[p]) / float64(total[p])
		}
		resp.Fallback = append(resp.Fallback, &analyticsv1.PlacementFallbackShare{PlacementId: p, FallbackShare: share})
	}
	return resp, nil
}

// GetChannelFunnel splits the funnel by acquisition channel (source, medium,
// campaign) over [from, to]. Admin only; seller_id optionally narrows it.
func (s *Handler) GetChannelFunnel(ctx context.Context, req *analyticsv1.GetChannelFunnelRequest) (*analyticsv1.GetChannelFunnelResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetFrom() != nil && req.GetTo() != nil && req.GetFrom().AsTime().After(req.GetTo().AsTime()) {
		return nil, status.Error(codes.InvalidArgument, "from must not be after to")
	}
	cr, ok := s.repo.(query.ChannelFunnelRepository)
	if !ok {
		return nil, s.fail(ctx, query.ErrUnsupported)
	}
	from, to := window(req.GetFrom(), req.GetTo())
	data, err := cr.ChannelFunnel(ctx, strings.TrimSpace(req.GetSellerId()), from, to)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	resp := &analyticsv1.GetChannelFunnelResponse{Rows: make([]*analyticsv1.ChannelFunnelRow, 0, len(data))}
	for _, d := range data {
		resp.Rows = append(resp.Rows, &analyticsv1.ChannelFunnelRow{
			Source: d.Source, Medium: d.Medium, Campaign: d.Campaign,
			Impressions: d.Impressions, Views: d.Views, Adds: d.Adds,
			BeginCheckouts: d.BeginCheckouts, Purchases: d.Purchases,
		})
	}
	return resp, nil
}

func (s *Handler) GetSearchPerformance(ctx context.Context, req *analyticsv1.GetSearchPerformanceRequest) (*analyticsv1.GetSearchPerformanceResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	hours := req.GetWindowHours()
	if hours == 0 {
		hours = defaultSearchPerformanceWindowHours
	}
	if hours > maxSearchPerformanceWindowHours {
		return nil, status.Errorf(codes.InvalidArgument, "window_hours must be between 1 and %d", maxSearchPerformanceWindowHours)
	}
	pr, ok := s.repo.(query.PerformanceRepository)
	if !ok {
		return nil, s.fail(ctx, query.ErrUnsupported)
	}
	now := s.now().UTC()
	data, err := pr.SearchPerformance(ctx, now.Add(-time.Duration(hours)*time.Hour), now, s.attributionHours)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	resp := &analyticsv1.GetSearchPerformanceResponse{
		Rows:                   make([]*analyticsv1.RecommendationPerformanceRow, 0, len(data)),
		WindowHours:            hours,
		AttributionWindowHours: uint32(s.attributionHours), //nolint:gosec // bounded config value
	}
	for _, d := range data {
		row := &analyticsv1.RecommendationPerformanceRow{
			PlacementId:     query.SearchResultsPlacement,
			ModelVersion:    d.ModelVersion,
			Impressions:     d.Impressions,
			ItemImpressions: d.ItemImpressions,
			Clicks:          d.Clicks,
			AddToCarts:      d.AddToCarts,
			Purchases:       d.Purchases,
		}
		if d.ItemImpressions > 0 {
			row.Ctr = float64(d.Clicks) / float64(d.ItemImpressions)
		}
		if d.MatureClicks > 0 {
			row.ConversionRate = float64(d.MaturePurchases) / float64(d.MatureClicks)
		}
		resp.Rows = append(resp.Rows, row)
	}
	return resp, nil
}
