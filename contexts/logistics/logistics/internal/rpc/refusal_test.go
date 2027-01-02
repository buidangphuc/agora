package rpc_test

import (
	"maps"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
)

func wantReason(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != code {
		t.Errorf("code = %v (%v), want %v", st.Code(), err, code)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetDomain() != "logistics" || info.GetReason() != reason || !maps.Equal(info.GetMetadata(), metadata) {
				t.Errorf("info = %v, want %s %v", info, reason, metadata)
			}
			return
		}
	}
	t.Errorf("%v has no ErrorInfo, want %s", err, reason)
}

func TestAMoveOverALimitNamesItsReason(t *testing.T) {
	f := setup(t)
	p := f.parcel(t)
	long := move(p, pickedUp, 1)
	long.Note = strings.Repeat("ă", 201)
	_, err := f.h.MoveParcel(admin(), long)
	wantReason(t, err, codes.InvalidArgument, "PARCEL_NOTE_LENGTH", map[string]string{"max": "200"})
	for _, n := range []int{0, 51} {
		moves := make([]*logisticsv1.MoveParcelRequest, n)
		for i := range moves {
			moves[i] = move(p, pickedUp, 1)
		}
		_, err := f.h.MoveParcels(admin(), &logisticsv1.MoveParcelsRequest{Moves: moves})
		wantReason(t, err, codes.InvalidArgument, "PARCEL_MOVES_COUNT", map[string]string{"min": "1", "max": "50"})
	}
}
