package rpc

import (
	"context"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

func newErrorTable() (grpcx.ErrorTable, error) {
	return grpcx.NewErrorTable(
		grpcx.Rule{Target: query.ErrUnsupported, Code: codes.Unavailable, Message: "not available on this warehouse"},
	)
}

func (h *Handler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}
