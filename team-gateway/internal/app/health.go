package app

import (
	"context"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/healthx"
)

const healthCheckProcedure = "/grpc.health.v1.Health/Check"

func newHealth(logger *slog.Logger) (*healthx.Health, error) {
	h, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return nil, err
	}
	h.Server().SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	return h, nil
}

func healthHandler(srv *health.Server) (string, http.Handler) {
	return healthCheckProcedure, connect.NewUnaryHandler(
		healthCheckProcedure,
		func(ctx context.Context, req *connect.Request[grpc_health_v1.HealthCheckRequest]) (*connect.Response[grpc_health_v1.HealthCheckResponse], error) {
			resp, err := srv.Check(ctx, req.Msg)
			if err != nil {
				return nil, connect.NewError(connect.Code(status.Code(err)), err)
			}
			return connect.NewResponse(resp), nil
		},
	)
}
