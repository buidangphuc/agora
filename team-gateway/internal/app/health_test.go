package app

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/healthx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"
)

func TestReadinessIsNotServingBeforeTheFirstProbe(t *testing.T) {
	health, err := newHealth(slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	probed := make(chan struct{})
	health.Register("revocation", func(context.Context) error { <-probed; return nil })
	status := func(service string) grpc_health_v1.HealthCheckResponse_ServingStatus {
		resp, err := health.Server().Check(context.Background(), &grpc_health_v1.HealthCheckRequest{Service: service})
		if err != nil {
			t.Fatalf("Check(%q): %v", service, err)
		}
		return resp.GetStatus()
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- health.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })

	if got := status(""); got != notServing {
		t.Errorf("readiness before the first probe finished = %v, want NOT_SERVING", got)
	}
	if got := status(healthx.LivenessService); got != serving {
		t.Errorf("liveness before the first probe finished = %v, want SERVING", got)
	}

	close(probed)
	testkit.Eventually(t, 5*time.Second, func() bool { return status("") == serving })
}
