package rpc_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func (e *accEnv) seedStatus(status string) string {
	e.t.Helper()
	id := "u-status-" + status
	if _, err := e.users.Create(context.Background(), store.User{
		ID: id, Phone: storetest.Phone(id), DisplayName: id, PasswordHash: "x", Roles: []string{"buyer"}, Status: status,
	}); err != nil {
		e.t.Fatalf("seed %s user: %v", status, err)
	}
	return id
}

func (e *accEnv) listedStatuses(req *identityv1.ListUsersRequest) map[string]identityv1.UserStatus {
	e.t.Helper()
	res, err := e.h.ListUsers(adminCtx(e.adminID), req)
	if err != nil {
		e.t.Fatalf("ListUsers: %v", err)
	}
	out := map[string]identityv1.UserStatus{}
	for _, u := range res.GetUsers() {
		out[u.GetId()] = u.GetStatus()
	}
	return out
}

func TestListUsersReportsAndFiltersEveryStatusAnAdminCanSet(t *testing.T) {
	e := newAccEnv(t)
	want := map[string]identityv1.UserStatus{}
	for stored, wire := range map[string]identityv1.UserStatus{
		"active":     identityv1.UserStatus_USER_STATUS_ACTIVE,
		"restricted": identityv1.UserStatus_USER_STATUS_RESTRICTED,
		"suspended":  identityv1.UserStatus_USER_STATUS_SUSPENDED,
		"banned":     identityv1.UserStatus_USER_STATUS_BANNED,
	} {
		want[e.seedStatus(stored)] = wire
	}

	all := e.listedStatuses(&identityv1.ListUsersRequest{Query: "u-status-"})
	if len(all) != len(want) {
		t.Errorf("listed %d users, want %d", len(all), len(want))
	}
	for id, wire := range want {
		if all[id] != wire {
			t.Errorf("%s is listed as %s, want %s", id, all[id], wire)
		}
		only := e.listedStatuses(&identityv1.ListUsersRequest{Query: "u-status-", Status: wire})
		if len(only) != 1 || only[id] != wire {
			t.Errorf("filter %s lists %v, want only %s", wire, only, id)
		}
	}
}
