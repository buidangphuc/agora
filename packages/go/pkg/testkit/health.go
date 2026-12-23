package testkit

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health/grpc_health_v1"
)

// WaitServing polls the overall health status behind conn, starting before the
// server listens, until it is SERVING. A service answers NOT_SERVING until its
// first probe has passed. When ctx ends first it returns the last response and
// an error.
func WaitServing(ctx context.Context, conn grpc.ClientConnInterface) (*grpc_health_v1.HealthCheckResponse, error) {
	client := grpc_health_v1.NewHealthClient(conn)
	for {
		resp, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
		if err != nil || resp.GetStatus() == grpc_health_v1.HealthCheckResponse_SERVING {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return resp, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}
