package rpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
)

func newErrorTableHandler(t *testing.T) *SharingHandler {
	t.Helper()
	h, err := NewSharingHandler(sharelink.NewService(nil), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// Scenario: A non-domain error hides its cause.
func TestSharingErrorHidesInternalCause(t *testing.T) {
	err := newErrorTableHandler(t).fail(context.Background(), errors.New("pq: connection refused 10.0.0.5"))
	st, _ := status.FromError(err)
	if st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("got %v %q", st.Code(), st.Message())
	}
}

func TestSharingErrorKeepsCancellationAndDeadline(t *testing.T) {
	cases := map[error]codes.Code{
		context.Canceled:         codes.Canceled,
		context.DeadlineExceeded: codes.DeadlineExceeded,
	}
	for in, want := range cases {
		err := newErrorTableHandler(t).fail(context.Background(), fmt.Errorf("query 10.0.0.5: %w", in))
		st, _ := status.FromError(err)
		if st.Code() != want || st.Message() != in.Error() {
			t.Errorf("%v: got %v %q", in, st.Code(), st.Message())
		}
	}
}

// Scenarios: Unknown short code is NotFound; Empty target or empty code is InvalidArgument.
func TestSharingErrorTable(t *testing.T) {
	cases := map[error]codes.Code{
		sharelink.ErrShareLinkNotFound: codes.NotFound,
		sharelink.ErrEmptyTargetType:   codes.InvalidArgument,
		sharelink.ErrEmptyTargetID:     codes.InvalidArgument,
		sharelink.ErrEmptyShortCode:    codes.InvalidArgument,
		sharelink.ErrInvalidTargetType: codes.InvalidArgument,
		sharelink.ErrTargetIDTooLong:   codes.InvalidArgument,
		sharelink.ErrInvalidUTM:        codes.InvalidArgument,
	}
	for in, want := range cases {
		if got := status.Code(newErrorTableHandler(t).fail(context.Background(), in)); got != want {
			t.Errorf("%v: got %v want %v", in, got, want)
		}
	}
}
