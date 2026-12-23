package rpc

import (
	"context"
	"sort"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
)

// TrackingThresholds are the limits GetTrackingQualityReport derives its status
// from (TRACKING_* settings).
type TrackingThresholds struct {
	StaleAfter             time.Duration
	LagP95Max              time.Duration
	MissingListingMaxRatio float64
}

// DefaultTrackingThresholds are the documented setting defaults.
var DefaultTrackingThresholds = TrackingThresholds{
	StaleAfter:             900 * time.Second,
	LagP95Max:              300 * time.Second,
	MissingListingMaxRatio: 0.05,
}

// WithTrackingThresholds overrides the tracking quality thresholds.
func WithTrackingThresholds(t TrackingThresholds) Option {
	return func(s *Handler) { s.thresholds = t }
}

// GetTrackingQualityReport measures the tracking stream over a trailing window
// (1 to 168 hours, default 24) and derives OK or DEGRADED with sorted reasons
// stale, lagging and incomplete. Admin only.
func (s *Handler) GetTrackingQualityReport(ctx context.Context, req *analyticsv1.GetTrackingQualityReportRequest) (*analyticsv1.GetTrackingQualityReportResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	hours := req.GetWindowHours()
	if hours == 0 {
		hours = defaultQualityWindowHours
	}
	if hours > maxQualityWindowHours {
		return nil, status.Errorf(codes.InvalidArgument, "window_hours must be between 1 and %d", maxQualityWindowHours)
	}
	qr, ok := s.repo.(query.QualityRepository)
	if !ok {
		return nil, s.fail(ctx, query.ErrUnsupported)
	}
	now := s.now().UTC()
	data, err := qr.TrackingQuality(ctx, now.Add(-time.Duration(hours)*time.Hour), now)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	resp := &analyticsv1.GetTrackingQualityReportResponse{
		Types:             make([]*analyticsv1.TrackingTypeQuality, 0, len(data.Types)),
		LagP50Seconds:     data.LagP50Seconds,
		LagP95Seconds:     data.LagP95Seconds,
		DecodeFailures:    data.DecodeFailures,
		DuplicatesSkipped: data.Duplicates,
		WindowHours:       hours,
	}
	if !data.LastIngestedAt.IsZero() {
		resp.LastIngestedAt = timestamppb.New(data.LastIngestedAt)
	}
	var total int64
	incomplete := false
	for _, t := range data.Types {
		total += t.Events
		if t.ListingScoped && t.MissingListingRatio > s.thresholds.MissingListingMaxRatio {
			incomplete = true
		}
		resp.Types = append(resp.Types, &analyticsv1.TrackingTypeQuality{
			EventType:           t.EventType,
			Events:              t.Events,
			Visitors:            t.Visitors,
			MissingListingRatio: t.MissingListingRatio,
			ListingScoped:       t.ListingScoped,
		})
	}

	var reasons []string
	if total == 0 || data.LastIngestedAt.IsZero() || now.Sub(data.LastIngestedAt) > s.thresholds.StaleAfter {
		reasons = append(reasons, "stale")
	}
	if data.HasLag && data.LagP95Seconds > s.thresholds.LagP95Max.Seconds() {
		reasons = append(reasons, "lagging")
	}
	if incomplete {
		reasons = append(reasons, "incomplete")
	}
	reasons = append(reasons, s.reconcileReasons(ctx, now)...)
	sort.Strings(reasons)
	resp.Reasons = reasons
	resp.Status = statusOK
	for _, r := range reasons {
		if r != "ga4_missing" {
			resp.Status = statusDegraded
		}
	}
	return resp, nil
}
