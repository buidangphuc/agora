package rpc

import (
	"context"
	"errors"
	"strconv"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

const maxSavedQueryRunes = 200

var errSavedQueryTooLong = errors.New("saved search words are too long")

func newErrorTable() (grpcx.ErrorTable, error) {
	return grpcx.NewErrorTable(
		grpcx.Rule{Target: store.ErrSavedSearchNotFound, Code: codes.NotFound, Message: "saved search not found"},
		grpcx.Rule{Target: errSavedQueryTooLong, Code: codes.InvalidArgument, Reason: "SAVED_SEARCH_TOO_LONG", Domain: "search", Metadata: map[string]string{"max": strconv.Itoa(maxSavedQueryRunes)}},
	)
}

func (h *Handler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}
