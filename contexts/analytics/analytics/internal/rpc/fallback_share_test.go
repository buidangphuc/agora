package rpc_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func fallbackShare(t *testing.T, modelVersions ...string) float64 {
	t.Helper()
	stub := &stubPerf{}
	for _, v := range modelVersions {
		stub.rows = append(stub.rows, query.PerformanceRow{PlacementID: "home_feed", ModelVersion: v, Impressions: 1})
	}
	resp, err := mustHandler(stub).GetRecommendationPerformance(asPrincipal("admin-1", "user", "insight.view"), &analyticsv1.GetRecommendationPerformanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Fallback) != 1 {
		t.Fatalf("fallback = %+v, want one placement", resp.Fallback)
	}
	return resp.Fallback[0].FallbackShare
}

func TestFallbackShareReadsTheTierOfTheModelVersion(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/recommendation-tiers.json")
	if err != nil {
		t.Fatal(err)
	}
	var tiers []struct {
		Tier     string
		Fallback bool
	}
	if err := json.Unmarshal(raw, &tiers); err != nil {
		t.Fatal(err)
	}
	if len(tiers) == 0 {
		t.Fatal("no tiers in the shared list")
	}
	for _, tier := range tiers {
		want := 0.0
		if tier.Fallback {
			want = 1
		}
		if got := fallbackShare(t, "g1/"+tier.Tier+"/similarity/none"); got != want {
			t.Errorf("tier %s: fallback share = %v, want %v", tier.Tier, got, want)
		}
	}
}

func TestFallbackShareOfAnOutage(t *testing.T) {
	outage := "serving-fallback/serving-fallback/similarity/none"
	if got := fallbackShare(t, outage, outage); got != 1 {
		t.Errorf("full outage: fallback share = %v, want 1", got)
	}
	if got := fallbackShare(t, outage, "g1/user_precomputed/gbdt/recs-home-feed-ranker:control"); got != 0.5 {
		t.Errorf("half outage: fallback share = %v, want 0.5", got)
	}
	if got := fallbackShare(t, "g1/user_precomputed/gbdt/popular", "popular@rules-v1"); got != 0 {
		t.Errorf("no fallback: share = %v, want 0", got)
	}
}
