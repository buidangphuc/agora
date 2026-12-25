package rpc_test

import (
	"math"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
)

func TestServiceLevelBelowTheMinimumIsRefusedWithoutRedisRead(t *testing.T) {
	f := startFakeRedis(t)
	f.set(fcKey, storedPayload([]storedDay{{p50: 4, spread: 1}}))
	h := mustHandler(&spyRepo{}, rpc.WithForecastStore(f.store(t)))
	for _, level := range []float64{math.Nextafter(0.90, 0), 0.8999, 0.5, 0.01, -0.95, math.Inf(-1), math.NaN()} {
		_, err := h.GetDemandForecast(sellerCtx(), forecastReq(14, 1, level))
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(status.Convert(err).Message(), "service_level must be at least 0.90") {
			t.Errorf("level %v: err = %v, want InvalidArgument naming service_level and 0.90", level, err)
		}
	}
	if calls := f.getCalls(); len(calls) != 0 {
		t.Errorf("redis reads = %v, want none", calls)
	}
	for level, factor := range map[float64]float64{0: 1.65, 0.90: 1.28} {
		resp, err := h.GetDemandForecast(sellerCtx(), forecastReq(14, 1, level))
		if err != nil || math.Abs(resp.GetSafetyStock()-factor) > 1e-9 {
			t.Errorf("level %v: safety stock %v (%v), want %v", level, resp.GetSafetyStock(), err, factor)
		}
	}
}

func TestSafetyFactorNeverFallsOverTheServiceLevelsThatAreAccepted(t *testing.T) {
	f := startFakeRedis(t)
	f.set(fcKey, storedPayload([]storedDay{{p50: 4, spread: 1}}))
	h := mustHandler(&spyRepo{}, rpc.WithForecastStore(f.store(t)))
	rapid.Check(t, func(t *rapid.T) {
		level := rapid.OneOf(rapid.SampledFrom([]float64{0.01, 0.8999, 0.90, 0.9499, 0.95, 0.9899, 0.99, 1}), rapid.Float64Range(0.01, 1))
		a, b := level.Draw(t, "level"), level.Draw(t, "other level")
		factor := func(level float64) (float64, bool) {
			resp, err := h.GetDemandForecast(sellerCtx(), forecastReq(14, 1, level))
			if accepted := err == nil; accepted != (level >= 0.90) {
				t.Fatalf("level %v: accepted = %v (%v)", level, accepted, err)
			}
			return resp.GetSafetyStock(), err == nil
		}
		low, lowAccepted := factor(min(a, b))
		high, highAccepted := factor(max(a, b))
		if lowAccepted && highAccepted && low > high {
			t.Fatalf("level %v has factor %v, level %v has factor %v", min(a, b), low, max(a, b), high)
		}
	})
}
