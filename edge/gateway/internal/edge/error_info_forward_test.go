package edge

import (
	"errors"
	"maps"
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

func forwardedInfo(t *testing.T, code codes.Code, info *errdetails.ErrorInfo) *errdetails.ErrorInfo {
	t.Helper()
	st, err := status.New(code, "refused").WithDetails(info)
	if err != nil {
		t.Fatal(err)
	}
	var ce *connect.Error
	if !errors.As(toConnectErr(st.Err()), &ce) || len(ce.Details()) != 1 {
		t.Fatalf("connect error = %v, want one detail", ce)
	}
	v, err := ce.Details()[0].Value()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := v.(*errdetails.ErrorInfo)
	if !ok || got.GetDomain() != info.GetDomain() || got.GetReason() != info.GetReason() {
		t.Fatalf("detail = %v, want the domain and the reason of %v", v, info)
	}
	return got
}

func TestTheAllowedNumberOfTheFlashLimitReachesTheClient(t *testing.T) {
	got := forwardedInfo(t, codes.FailedPrecondition, &errdetails.ErrorInfo{
		Domain: "order", Reason: "FLASH_BUYER_LIMIT", Metadata: map[string]string{"allowed": "2", "buyer_id": "u-1"},
	})
	if want := map[string]string{"allowed": "2"}; !maps.Equal(got.GetMetadata(), want) {
		t.Errorf("metadata = %v, want %v", got.GetMetadata(), want)
	}
}

func TestUnlistedMetadataOfARefusalIsDropped(t *testing.T) {
	for name, tc := range map[string]struct {
		code                codes.Code
		domain, reason, key string
	}{
		"another key":    {codes.FailedPrecondition, "order", "FLASH_BUYER_LIMIT", "buyer_id"},
		"another reason": {codes.FailedPrecondition, "order", "PRICE_CHANGED", "allowed"},
		"another domain": {codes.FailedPrecondition, "promotion.platform", "FLASH_BUYER_LIMIT", "allowed"},
		"unavailable":    {codes.Unavailable, "order", "FLASH_BUYER_LIMIT", "allowed"},
		"another code":   {codes.ResourceExhausted, "order", "FLASH_BUYER_LIMIT", "allowed"},
	} {
		got := forwardedInfo(t, tc.code, &errdetails.ErrorInfo{Domain: tc.domain, Reason: tc.reason, Metadata: map[string]string{tc.key: "2"}})
		if len(got.GetMetadata()) != 0 {
			t.Errorf("%s: metadata = %v, want none", name, got.GetMetadata())
		}
	}
}
