package rpc_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/observability"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func TestTrackingQualityReportAnswersWithEnums(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	ok := query.TrackingQualityData{
		Types:          []query.TypeQuality{{EventType: "add_to_cart", Events: 10, ListingScoped: true}},
		LastIngestedAt: now.Add(-time.Minute),
	}
	bad := query.TrackingQualityData{
		Types:         []query.TypeQuality{{EventType: "unspecified", Events: 10, MissingListingRatio: 0.5, ListingScoped: true}},
		HasLag:        true,
		LagP95Seconds: 999, LastIngestedAt: now.Add(-time.Hour),
	}
	cases := []struct {
		name    string
		data    query.TrackingQualityData
		health  analyticsv1.TrackingHealth
		issues  []analyticsv1.TrackingIssue
		tracked analyticsv1.EventType
		text    string
	}{
		{
			"ok", ok, analyticsv1.TrackingHealth_TRACKING_HEALTH_OK, nil,
			analyticsv1.EventType_EVENT_TYPE_ADD_TO_CART, "add_to_cart",
		},
		{
			"degraded in the order of the words", bad, analyticsv1.TrackingHealth_TRACKING_HEALTH_DEGRADED,
			[]analyticsv1.TrackingIssue{
				analyticsv1.TrackingIssue_TRACKING_ISSUE_INCOMPLETE,
				analyticsv1.TrackingIssue_TRACKING_ISSUE_LAGGING,
				analyticsv1.TrackingIssue_TRACKING_ISSUE_STALE,
			},
			analyticsv1.EventType_EVENT_TYPE_UNSPECIFIED, "unspecified",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp, err := serviceAt(now, &stubQuality{data: c.data}).GetTrackingQualityReport(
				asPrincipal("admin-1", "user", "insight.view"), &analyticsv1.GetTrackingQualityReportRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if resp.GetHealth() != c.health || !slices.Equal(resp.GetIssues(), c.issues) {
				t.Errorf("health/issues = %v/%v, want %v/%v", resp.GetHealth(), resp.GetIssues(), c.health, c.issues)
			}
			got := resp.GetTypes()[0]
			if got.GetTrackedType() != c.tracked || got.GetEventType() != c.text { //nolint:staticcheck
				t.Errorf("tracked_type/event_type = %v/%q, want %v/%q", got.GetTrackedType(), got.GetEventType(), c.tracked, c.text) //nolint:staticcheck
			}
		})
	}
}

func TestAiSurfaceReportNamesTheSurface(t *testing.T) {
	repo := &reportsRepo{ai: []query.AiSurfaceRow{{Surface: "chat_copilot"}, {Surface: "widget"}}}
	resp, err := rpHandler(repo).GetAiSurfaceReport(rpAdmin(), &analyticsv1.GetAiSurfaceReportRequest{})
	if err != nil {
		t.Fatal(err)
	}
	want := []analyticsv1.AiSurface{analyticsv1.AiSurface_AI_SURFACE_CHAT_COPILOT, analyticsv1.AiSurface_AI_SURFACE_UNSPECIFIED}
	for i, row := range resp.GetRows() {
		if row.GetAiSurface() != want[i] || row.GetSurface() != repo.ai[i].Surface { //nolint:staticcheck
			t.Errorf("row %d = %v/%q, want %v/%q", i, row.GetAiSurface(), row.GetSurface(), want[i], repo.ai[i].Surface) //nolint:staticcheck
		}
	}
}

func TestReconciliationIssuesAreEnumsAndAMissingImportKeepsHealthOK(t *testing.T) {
	cases := []struct {
		name   string
		rec    query.GA4Reconcile
		health analyticsv1.TrackingHealth
		issue  analyticsv1.TrackingIssue
	}{
		{
			"missing import",
			query.GA4Reconcile{},
			analyticsv1.TrackingHealth_TRACKING_HEALTH_OK,
			analyticsv1.TrackingIssue_TRACKING_ISSUE_GA4_MISSING,
		},
		{
			"divergence", rcOne("view", 10, 100), analyticsv1.TrackingHealth_TRACKING_HEALTH_DEGRADED,
			analyticsv1.TrackingIssue_TRACKING_ISSUE_GA4_DIVERGENCE,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := rcReport(t, &stubReconcile{stubQuality: rcHealthy(), rec: c.rec}, observability.NewReconcileGauge(), 0.35)
			if resp.GetHealth() != c.health || !slices.Equal(resp.GetIssues(), []analyticsv1.TrackingIssue{c.issue}) {
				t.Errorf("health/issues = %v/%v, want %v/[%v]", resp.GetHealth(), resp.GetIssues(), c.health, c.issue)
			}
		})
	}
}
