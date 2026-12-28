package rpc_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/forecaststore"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func startRedis(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	testkit.RequireDocker(t)
	ctr, err := testcontainers.Run(ctx, "redis:7.4.11-alpine@sha256:d9436322172a5b482c187bf1f363d3c4fea086fcca6b9c8a94de8f0f39ed3193",
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithWaitStrategy(wait.ForLog("Ready to accept connections"), wait.ForListeningPort("6379/tcp")))
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	endpoint, err := ctr.PortEndpoint(ctx, "6379/tcp", "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}
	return endpoint
}

func TestGetDemandForecastP95Within30ms(t *testing.T) {
	const reads, budget = 200, 30 * time.Millisecond
	addr := startRedis(t)
	seed := redis.NewClient(&redis.Options{Addr: addr, DB: 3})
	t.Cleanup(func() { _ = seed.Close() })
	if err := seed.Set(context.Background(), fcKey, fcPayload("seasonal_naive_v1", false, fcPoints(14, 1, 3, 5)), time.Hour).Err(); err != nil {
		t.Fatalf("seed forecast: %v", err)
	}
	store, err := forecaststore.New("redis://"+addr+"/3", time.Second)
	if err != nil {
		t.Fatalf("forecaststore.New: %v", err)
	}
	client := analyticsv1.NewAnalyticsQueryServiceClient(
		startServer(t, sdkconfig.GRPC{}, mustHandler(&spyRepo{}, rpc.WithForecastStore(store))))
	ctx := metadata.AppendToOutgoingContext(context.Background(),
		"x-principal-id", "s1", "x-principal-type", "user", "x-principal-scopes", "seller")

	took := make([]time.Duration, 0, reads)
	for range reads {
		start := time.Now()
		resp, err := client.GetDemandForecast(ctx, forecastReq(14, 0, 0))
		took = append(took, time.Since(start))
		if err != nil {
			t.Fatalf("GetDemandForecast: %v", err)
		}
		if len(resp.GetDailyForecasts()) != 14 {
			t.Fatalf("points = %d, want 14", len(resp.GetDailyForecasts()))
		}
	}
	slices.Sort(took)
	if p95 := took[reads*95/100-1]; p95 > budget {
		t.Errorf("p95 of %d reads = %v, want at most %v", reads, p95, budget)
	}
}
