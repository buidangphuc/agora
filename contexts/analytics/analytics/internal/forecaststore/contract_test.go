package forecaststore_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/forecaststore"
)

func TestGetDecodesTheForecastJobGolden(t *testing.T) {
	raw, err := os.ReadFile("../../../forecast/tests/golden/listing_forecast.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var golden struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("decode golden: %v", err)
	}
	f := startFake(t)
	f.set(golden.Key, string(golden.Value))

	got, found, err := newStore(t, f.url(3), time.Second).Get(context.Background(), "S1", "L1")
	if err != nil || !found {
		t.Fatalf("Get: found=%v err=%v", found, err)
	}
	if got.ModelVersion != "lgbm_quantile_v1" || got.IsColdStart {
		t.Errorf("model=%q cold=%v", got.ModelVersion, got.IsColdStart)
	}
	if want := time.Date(2026, 11, 10, 2, 45, 7, 123456000, time.UTC); !got.GeneratedAt.Equal(want) {
		t.Errorf("generated_at = %v, want %v", got.GeneratedAt, want)
	}
	if len(got.Points) != 14 {
		t.Fatalf("points = %d, want 14", len(got.Points))
	}
	first := forecaststore.Point{Date: "2026-11-10", P10: 3.98, P50: 3.99, P90: 4}
	if !reflect.DeepEqual(got.Points[0], first) || got.Points[13].Date != "2026-11-23" {
		t.Errorf("first=%+v last=%+v", got.Points[0], got.Points[13])
	}
}
