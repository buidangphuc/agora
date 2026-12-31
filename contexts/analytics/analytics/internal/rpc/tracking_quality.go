package rpc

import (
	"context"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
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
			EventType:           string(t.EventType), //nolint:staticcheck
			TrackedType:         trackedType(t.EventType),
			Events:              t.Events,
			Visitors:            t.Visitors,
			MissingListingRatio: t.MissingListingRatio,
			ListingScoped:       t.ListingScoped,
		})
	}

	var issues []analyticsv1.TrackingIssue
	if total == 0 || data.LastIngestedAt.IsZero() || now.Sub(data.LastIngestedAt) > s.thresholds.StaleAfter {
		issues = append(issues, analyticsv1.TrackingIssue_TRACKING_ISSUE_STALE)
	}
	if data.HasLag && data.LagP95Seconds > s.thresholds.LagP95Max.Seconds() {
		issues = append(issues, analyticsv1.TrackingIssue_TRACKING_ISSUE_LAGGING)
	}
	if incomplete {
		issues = append(issues, analyticsv1.TrackingIssue_TRACKING_ISSUE_INCOMPLETE)
	}
	issues = append(issues, s.reconcileIssues(ctx, now)...)
	slices.SortFunc(issues, func(a, b analyticsv1.TrackingIssue) int {
		return strings.Compare(enumtext.Of(a), enumtext.Of(b))
	})
	resp.Issues = issues
	resp.Health = analyticsv1.TrackingHealth_TRACKING_HEALTH_OK
	for _, issue := range issues {
		resp.Reasons = append(resp.Reasons, enumtext.Of(issue)) //nolint:staticcheck
		if issue != analyticsv1.TrackingIssue_TRACKING_ISSUE_GA4_MISSING {
			resp.Health = analyticsv1.TrackingHealth_TRACKING_HEALTH_DEGRADED
		}
	}
	resp.Status = strings.ToUpper(enumtext.Of(resp.Health)) //nolint:staticcheck
	return resp, nil
}

func trackedType(stored warehouse.EventType) analyticsv1.EventType {
	typed, _ := enumtext.Parse[analyticsv1.EventType](string(stored))
	return typed
}
