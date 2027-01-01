package rpc

import (
	"context"
	"regexp"
	"strings"

	"google.golang.org/grpc/status"
)

var idInText = regexp.MustCompile(`[A-Za-z0-9_.-]+[:/][A-Za-z0-9_.:/-]*[A-Za-z0-9]|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

type hiddenError struct {
	err error
	ids []string
}

func (h hiddenError) Error() string {
	text := idInText.ReplaceAllString(h.err.Error(), "[id]")
	for _, id := range h.ids {
		if id != "" {
			text = strings.ReplaceAll(text, id, "[id]")
		}
	}
	return text
}

func (h hiddenError) Unwrap() error { return h.err }

func (h *Handler) failHiding(ctx context.Context, err error, ids ...string) error {
	if _, direct := err.(interface{ GRPCStatus() *status.Status }); direct { //nolint:errorlint // a direct status passes unchanged
		return h.fail(ctx, err)
	}
	return h.fail(ctx, hiddenError{err: err, ids: ids})
}
