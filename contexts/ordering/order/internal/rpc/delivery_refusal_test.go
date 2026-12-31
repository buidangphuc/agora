package rpc

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
)

func TestAnOrderThatWasNotHandedOverHasItsReason(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := status.Convert(fail(context.Background(), logger, order.ErrNotHandedOver, notHandedOverRefusal))
	if st.Code() != codes.FailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition", st.Code())
	}
	var reasons []string
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			reasons = append(reasons, info.GetDomain()+"/"+info.GetReason())
		}
	}
	if len(reasons) != 1 || reasons[0] != "order/ORDER_NOT_HANDED_OVER" {
		t.Fatalf("reasons = %v, want order/ORDER_NOT_HANDED_OVER", reasons)
	}
}
