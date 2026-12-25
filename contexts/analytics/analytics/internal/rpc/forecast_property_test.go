package rpc_test

import (
	"fmt"
	"math"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

type storedDay struct{ p50, spread int }

func drawStoredDays(t *rapid.T) []storedDay {
	return rapid.SliceOfN(rapid.Custom(func(t *rapid.T) storedDay {
		return storedDay{rapid.IntRange(0, 50).Draw(t, "p50"), rapid.IntRange(0, 20).Draw(t, "spread")}
	}), 1, 28).Draw(t, "days")
}

func storedPayload(days []storedDay) string {
	pts := make([]string, len(days))
	for i, d := range days {
		pts[i] = fmt.Sprintf(`{"date":"day-%02d","p10":0,"p50":%d,"p90":%d}`, i, d.p50, d.p50+d.spread)
	}
	return fcPayload("seasonal_naive_v1", false, pts)
}

func leadTimeDemand(days []storedDay, leadTime int) (demand, meanSpread float64) {
	covered := days[:min(leadTime, len(days))]
	var spread int
	for _, d := range covered {
		demand += float64(d.p50)
		spread += d.spread
	}
	return demand, float64(spread) / float64(len(covered))
}

func forecastOf(t *rapid.T, h *rpc.Handler, horizon, leadTime int, level float64) *analyticsv1.GetDemandForecastResponse {
	resp, err := h.GetDemandForecast(sellerCtx(), forecastReq(int32(horizon), int32(leadTime), level))
	if err != nil {
		t.Fatalf("GetDemandForecast(horizon %d, lead time %d, level %v): %v", horizon, leadTime, level, err)
	}
	return resp
}

func TestReorderPointCoversTheLeadTimeWhateverTheHorizon(t *testing.T) {
	f := startFakeRedis(t)
	h := mustHandler(&spyRepo{}, rpc.WithForecastStore(f.store(t)))
	rapid.Check(t, func(t *rapid.T) {
		days := drawStoredDays(t)
		horizon := rapid.IntRange(1, 28).Draw(t, "horizon")
		leadTime := rapid.IntRange(1, 28).Draw(t, "lead time")
		f.set(fcKey, storedPayload(days))

		got := forecastOf(t, h, horizon, leadTime, 0.95)

		demand, meanSpread := leadTimeDemand(days, leadTime)
		safety := 1.65 * meanSpread
		if math.Abs(got.GetSafetyStock()-safety) > 1e-6 || math.Abs(got.GetSuggestedReorderPoint()-demand-safety) > 1e-6 {
			t.Fatalf("horizon %d, lead time %d: safety stock %v and reorder point %v, want %v and %v",
				horizon, leadTime, got.GetSafetyStock(), got.GetSuggestedReorderPoint(), safety, demand+safety)
		}
		if n := len(got.GetDailyForecasts()); n != min(horizon, len(days)) {
			t.Fatalf("horizon %d of %d stored days: %d points", horizon, len(days), n)
		}
	})
}

func TestSafetyStockNeverFallsWhenTheServiceLevelRises(t *testing.T) {
	f := startFakeRedis(t)
	h := mustHandler(&spyRepo{}, rpc.WithForecastStore(f.store(t)))
	rapid.Check(t, func(t *rapid.T) {
		f.set(fcKey, storedPayload(drawStoredDays(t)))
		leadTime := rapid.IntRange(1, 28).Draw(t, "lead time")
		level := rapid.OneOf(rapid.SampledFrom([]float64{0.90, 0.95, 0.99}), rapid.Float64Range(0.90, 0.999))
		a, b := level.Draw(t, "level"), level.Draw(t, "other level")

		low := forecastOf(t, h, 28, leadTime, min(a, b))
		high := forecastOf(t, h, 28, leadTime, max(a, b))

		if low.GetSafetyStock() < 0 || low.GetSafetyStock() > high.GetSafetyStock() ||
			low.GetSuggestedReorderPoint() > high.GetSuggestedReorderPoint() {
			t.Fatalf("level %v gives %v and %v, level %v gives %v and %v",
				min(a, b), low.GetSafetyStock(), low.GetSuggestedReorderPoint(),
				max(a, b), high.GetSafetyStock(), high.GetSuggestedReorderPoint())
		}
	})
}

func TestServiceLevelPicksTheSafetyFactor(t *testing.T) {
	f := startFakeRedis(t)
	h := mustHandler(&spyRepo{}, rpc.WithForecastStore(f.store(t)))
	f.set(fcKey, storedPayload([]storedDay{{p50: 4, spread: 1}}))
	for level, factor := range map[float64]float64{
		0: 1.65, 0.90: 1.28, 0.9499: 1.28, 0.95: 1.65, 0.9899: 1.65, 0.99: 2.33, 0.999: 2.33,
	} {
		resp, err := h.GetDemandForecast(sellerCtx(), forecastReq(14, 1, level))
		if err != nil {
			t.Fatalf("level %v: %v", level, err)
		}
		if math.Abs(resp.GetSafetyStock()-factor) > 1e-9 {
			t.Errorf("level %v: safety stock %v for a spread of 1, want %v", level, resp.GetSafetyStock(), factor)
		}
	}
}
