package edge

import (
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEveryReasonOfAnUpstreamReachesTheClient(t *testing.T) {
	for _, code := range []codes.Code{codes.FailedPrecondition, codes.Unavailable} {
		st, err := status.New(code, "refused").WithDetails(
			&errdetails.ErrorInfo{Domain: "identity", Reason: "OPEN_ORDERS", Metadata: map[string]string{"count": "3"}},
			&errdetails.DebugInfo{Detail: "10.0.0.7:5432"},
			&errdetails.ErrorInfo{Domain: "identity", Reason: "WALLET_BALANCE"},
		)
		if err != nil {
			t.Fatal(err)
		}
		var ce *connect.Error
		if !errors.As(toConnectErr(st.Err()), &ce) {
			t.Fatalf("%s: no connect error", code)
		}
		var got []string
		for _, d := range ce.Details() {
			v, err := d.Value()
			if err != nil {
				t.Fatal(err)
			}
			info, ok := v.(*errdetails.ErrorInfo)
			if !ok || len(info.GetMetadata()) != 0 {
				t.Fatalf("%s: detail %v, want only the domain and the reason", code, v)
			}
			got = append(got, info.GetDomain()+"/"+info.GetReason())
		}
		if want := []string{"identity/OPEN_ORDERS", "identity/WALLET_BALANCE"}; !slices.Equal(got, want) {
			t.Errorf("%s: reasons = %v, want %v", code, got, want)
		}
	}
}
