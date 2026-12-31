package edge_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func typedQuality(t *testing.T, quality *analyticsv1.GetTrackingQualityReportResponse) edge.TrackingQuality {
	t.Helper()
	f := newCockpitFixture(t)
	fa := &fakeAnalytics{
		summary: &analyticsv1.GetPlatformOrderSummaryResponse{},
		recent:  &analyticsv1.ListRecentOrdersResponse{},
		quality: quality,
	}
	w := f.get(f.handler(edge.CockpitConfig{}, fa), "Bearer "+f.token(t, "insight.view"))
	var body edge.CockpitMetricsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.TrackingQuality == nil {
		t.Fatalf("no tracking_quality in %s", w.Body.String())
	}
	return *body.TrackingQuality
}

func TestCockpitTrackingQualityIsWrittenFromTheTypedFields(t *testing.T) {
	got := typedQuality(t, &analyticsv1.GetTrackingQualityReportResponse{
		Health: analyticsv1.TrackingHealth_TRACKING_HEALTH_OK,
		Issues: []analyticsv1.TrackingIssue{analyticsv1.TrackingIssue_TRACKING_ISSUE_GA4_MISSING},
		Types:  []*analyticsv1.TrackingTypeQuality{{TrackedType: analyticsv1.EventType_EVENT_TYPE_ADD_TO_CART}},
	})
	if got.Status != "OK" || !reflect.DeepEqual(got.Reasons, []string{"ga4_missing"}) || got.Types[0].EventType != "add_to_cart" {
		t.Errorf("tracking_quality = %+v", got)
	}
}

func TestCockpitUnknownTrackingHealthNeverReadsOK(t *testing.T) {
	for _, health := range []analyticsv1.TrackingHealth{analyticsv1.TrackingHealth_TRACKING_HEALTH_UNSPECIFIED, 99} {
		got := typedQuality(t, &analyticsv1.GetTrackingQualityReportResponse{
			Status: "OK", //nolint:staticcheck
			Health: health,
			Types:  []*analyticsv1.TrackingTypeQuality{{}, {TrackedType: 999}},
		})
		if got.Status != "UNSPECIFIED" {
			t.Errorf("health %d: status = %q, want UNSPECIFIED", health, got.Status)
		}
		for _, row := range got.Types {
			if row.EventType != "unspecified" {
				t.Errorf("event_type = %q, want unspecified", row.EventType)
			}
		}
	}
}
