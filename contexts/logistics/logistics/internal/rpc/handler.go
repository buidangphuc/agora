package rpc

import (
	"log/slog"
	"time"

	"google.golang.org/grpc"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/store"
)

type Handler struct {
	logisticsv1.UnimplementedLogisticsServiceServer
}

func NewHandler(*store.Postgres, auditx.Writer, time.Duration, *slog.Logger) *Handler {
	return &Handler{}
}

func Register(s grpc.ServiceRegistrar, h *Handler) { logisticsv1.RegisterLogisticsServiceServer(s, h) }
