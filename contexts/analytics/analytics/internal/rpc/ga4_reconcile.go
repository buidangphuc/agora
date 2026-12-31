package rpc

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

// RatioGauge receives the per-type divergence ratio.
type RatioGauge interface {
	Set(eventType string, ratio float64)
}

// WithGA4Reconcile enables GA4 reconciliation in the tracking quality report.
func WithGA4Reconcile(maxDiffRatio float64, gauge RatioGauge) Option {
	return func(s *Handler) {
		s.reconcileOn, s.reconcileMax, s.reconcileGauge = true, maxDiffRatio, gauge
	}
}

// reconcileIssues returns extra report issues; read errors add none.
func (s *Handler) reconcileIssues(ctx context.Context, now time.Time) []analyticsv1.TrackingIssue {
	if !s.reconcileOn {
		return nil
	}
	rr, ok := s.repo.(query.GA4ReconcileRepository)
	if !ok {
		return nil
	}
	day := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	rec, err := rr.GA4Reconcile(ctx, day)
	if err != nil {
		return nil
	}
	if !rec.ImportRun {
		return []analyticsv1.TrackingIssue{analyticsv1.TrackingIssue_TRACKING_ISSUE_GA4_MISSING}
	}
	diverged := false
	for _, t := range rec.Types {
		var ratio float64
		d := t.GA4 - t.FirstParty
		if d < 0 {
			d = -d
		}
		if t.FirstParty > 0 {
			ratio = float64(d) / float64(t.FirstParty)
		} else {
			ratio = float64(d)
		}
		if s.reconcileGauge != nil {
			s.reconcileGauge.Set(t.EventType, ratio)
		}
		if ratio > s.reconcileMax {
			diverged = true
		}
	}
	if diverged {
		return []analyticsv1.TrackingIssue{analyticsv1.TrackingIssue_TRACKING_ISSUE_GA4_DIVERGENCE}
	}
	return nil
}
