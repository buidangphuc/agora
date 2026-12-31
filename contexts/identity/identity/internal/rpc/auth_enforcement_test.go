package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	errdetails "google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

// Login enforcement: Refusal does not leak the reason or note
func TestLoginRefusalLeaksNothing(t *testing.T) {
	e := newAccEnv(t)
	banned := e.seller("banned_user")
	susp := e.seller("susp_user")
	const note = "NOTE-LEAK-MARKER"
	until := accNow.Add(90 * time.Minute)
	if _, err := e.svc.SetUserStatus(context.Background(), e.adminID, banned, "banned", "scam", note, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetUserStatus(context.Background(), e.adminID, susp, "suspended", "scam", note, &until); err != nil {
		t.Fatal(err)
	}

	ah := rpc.NewAuthHandler(e.svc)
	var msgs []string
	for _, name := range []string{"banned_user", "susp_user"} {
		_, err := ah.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone(name), Password: "password123"})
		st, ok := status.FromError(err)
		if !ok || st.Code() != codes.PermissionDenied {
			t.Fatalf("%s: err = %v, want PermissionDenied", name, err)
		}
		if st.Message() != "account locked" {
			t.Fatalf("%s: message = %q", name, st.Message())
		}
		if len(st.Details()) != 1 {
			t.Fatalf("%s: details = %v, want one", name, st.Details())
		}
		info, ok := st.Details()[0].(*errdetails.ErrorInfo)
		if !ok || info.GetDomain() != "identity" || info.GetReason() != "ACCOUNT_LOCKED" || len(info.GetMetadata()) != 0 {
			t.Fatalf("%s: detail = %v, want identity/ACCOUNT_LOCKED alone", name, st.Details()[0])
		}
		for _, leak := range []string{"scam", note, "2026", "10:", "suspend", "ban"} {
			if strings.Contains(strings.ToLower(st.Message()), strings.ToLower(leak)) {
				t.Fatalf("%s: message leaks %q", name, leak)
			}
		}
		msgs = append(msgs, st.Message())
	}
	if msgs[0] != msgs[1] {
		t.Fatalf("messages differ: %v", msgs)
	}
}
