package edge

import (
	"testing"

	"connectrpc.com/connect"

	"github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1/verificationv1connect"
)

func TestReviewKycRequiresItsPermissionAtTheEdge(t *testing.T) {
	cases := []struct {
		name     string
		p        resolvedPrincipal
		wantCode connect.Code
	}{
		{"no principal", resolvedPrincipal{}, connect.CodeUnauthenticated},
		{"anonymous", resolvedPrincipal{id: "anonymous", ptype: "anonymous", scopes: []string{"listing.read"}}, connect.CodeUnauthenticated},
		{"buyer", resolvedPrincipal{id: "u-1", ptype: "user", scopes: []string{"listing.read", "engagement:write"}}, connect.CodePermissionDenied},
		{"admin scope only", resolvedPrincipal{id: "u-2", ptype: "user", scopes: []string{"listing.read", "admin"}}, connect.CodePermissionDenied},
		{"kyc.decide", resolvedPrincipal{id: "u-2", ptype: "user", scopes: []string{"listing.read", "kyc.decide"}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requireProcedureScope(verificationv1connect.VerificationServiceReviewKycProcedure, tc.p)
			if tc.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
			} else if connect.CodeOf(err) != tc.wantCode {
				t.Fatalf("want %v, got %v", tc.wantCode, err)
			}
		})
	}
}
