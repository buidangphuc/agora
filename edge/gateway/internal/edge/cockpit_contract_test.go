package edge_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func contractPrometheus(t *testing.T) string {
	t.Helper()
	const search, listing, ai = "platform.search.v1.SearchService", "platform.listing.v1.ListingService", "platform.ai.v1.AIService"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		samples := map[string]string{search: "0.01", listing: "0.25"}
		switch {
		case strings.Contains(q, "0.95"):
			samples = map[string]string{search: "13.5", listing: "40.5"}
		case strings.Contains(q, "0.99"):
			samples = map[string]string{search: "27.5", listing: "95.5"}
		case strings.Contains(q, "[1m]"):
			samples = map[string]string{search: "42.5", listing: "7.5", ai: "0"}
		}
		result := []map[string]any{}
		for service, value := range samples {
			result = append(result, map[string]any{"metric": map[string]string{"rpc_service": service}, "value": []any{1700000000, value}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": result}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestCockpitAnswerIsTheOneTheAdminAppReads(t *testing.T) {
	f := newCockpitFixture(t)
	jaeger, _ := upstreamCounter(t, `{"data":[{"traceID":"aaa111","spans":[{"spanID":"s0","operationName":"POST /api/orders","startTime":1759650000000000,"duration":512500,"references":[]}]}]}`)
	at := time.Date(2026, 10, 5, 8, 30, 0, 0, time.UTC)
	analytics := &fakeAnalytics{
		summary: &analyticsv1.GetPlatformOrderSummaryResponse{OrderCount: 1234, Gmv: 98765000},
		recent: &analyticsv1.ListRecentOrdersResponse{Orders: []*analyticsv1.RecentOrder{
			{OrderId: "order-1", SellerId: "seller-1", Total: 345000, PaidAt: timestamppb.New(at)},
		}},
		quality: &analyticsv1.GetTrackingQualityReportResponse{
			Status: "DEGRADED", Reasons: []string{"lagging"}, LastIngestedAt: timestamppb.New(at), //nolint:staticcheck
			Health: analyticsv1.TrackingHealth_TRACKING_HEALTH_DEGRADED, Issues: []analyticsv1.TrackingIssue{analyticsv1.TrackingIssue_TRACKING_ISSUE_LAGGING},
			LagP50Seconds: 1.5, LagP95Seconds: 400.5, DecodeFailures: 31, DuplicatesSkipped: 92,
			Types: []*analyticsv1.TrackingTypeQuality{{EventType: "view", TrackedType: analyticsv1.EventType_EVENT_TYPE_VIEW, Events: 1201, Visitors: 407, MissingListingRatio: 0.125, ListingScoped: true}},
		},
	}

	golden, err := os.ReadFile("testdata/cockpit.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]json.RawMessage
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]http.Handler{
		"complete": f.handler(edge.CockpitConfig{PrometheusURL: contractPrometheus(t), JaegerQueryURL: jaeger.URL, JaegerUIURL: "http://localhost:16686"}, analytics),
		"degraded": f.handler(edge.CockpitConfig{}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			w := f.get(h, "Bearer "+f.token(t, "insight.view"))
			var got map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if _, err := time.Parse(time.RFC3339, fmt.Sprint(got["timestamp"])); err != nil {
				t.Errorf("timestamp: %v", err)
			}
			got["timestamp"] = "2026-10-05T08:31:00Z"
			var expected map[string]any
			if err := json.Unmarshal(want[name], &expected); err != nil {
				t.Fatal(err)
			}
			gotText, _ := json.MarshalIndent(got, "", "  ")
			wantText, _ := json.MarshalIndent(expected, "", "  ")
			if !bytes.Equal(gotText, wantText) {
				t.Errorf("the answer differs from testdata/cockpit.golden.json\n got %s\nwant %s", gotText, wantText)
			}
		})
	}
}
