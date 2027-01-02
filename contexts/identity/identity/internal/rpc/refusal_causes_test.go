package rpc_test

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func wantCause(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	var got []*errdetails.ErrorInfo
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			got = append(got, info)
		}
	}
	if status.Code(err) != code || len(got) != 1 || got[0].GetDomain() != "identity" || got[0].GetReason() != reason || !maps.Equal(got[0].GetMetadata(), metadata) {
		t.Errorf("err = %v with %v, want %v %s %v", err, got, code, reason, metadata)
	}
}

func addressCaller() (*rpc.AddressHandler, context.Context) {
	return rpc.NewAddressHandler(storetest.NewInMemoryAddressRepository(), nil),
		withPrincipal(context.Background(), &commonv1.Principal{Id: "buyer-1", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER})
}

func addressRequest(name, phone, street string) *identityv1.CreateAddressRequest {
	return &identityv1.CreateAddressRequest{RecipientName: name, Phone: phone, Street: street, Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004"}
}

func TestDeliveryPhoneFollowsTheLoginRule(t *testing.T) {
	h, ctx := addressCaller()
	for _, raw := range []string{"0912345678", "091 234-5678", "+84 912.345.678"} {
		res, err := h.CreateAddress(ctx, addressRequest("An", raw, "1 Le Loi"))
		if err != nil {
			t.Fatalf("CreateAddress(%q): %v", raw, err)
		}
		if got := res.GetAddress().GetPhone(); got != "+84912345678" {
			t.Errorf("stored %q for %q", got, raw)
		}
		up, err := h.UpdateAddress(ctx, &identityv1.UpdateAddressRequest{Id: res.GetAddress().GetId(), RecipientName: "An", Phone: "(098) 765 4321", Street: "1 Le Loi", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004"})
		if err != nil || up.GetAddress().GetPhone() != "+84987654321" {
			t.Errorf("update = %v, %v", up.GetAddress().GetPhone(), err)
		}
	}
	for _, landline := range []string{"02412345678", "1", "not a phone"} {
		_, err := h.CreateAddress(ctx, addressRequest("An", landline, "1 Le Loi"))
		wantCause(t, err, codes.InvalidArgument, "PHONE_INVALID", nil)
	}
}

func TestAddressTextsHaveALimit(t *testing.T) {
	h, ctx := addressCaller()
	res, err := h.CreateAddress(ctx, addressRequest(" "+strings.Repeat("ệ", 80)+" ", "0912345678", strings.Repeat("đ", 200)))
	if err != nil {
		t.Fatalf("the longest texts: %v", err)
	}
	if got := res.GetAddress().GetRecipientName(); got != strings.Repeat("ệ", 80) {
		t.Errorf("name is not trimmed: %q", got)
	}
	for _, name := range []string{strings.Repeat("a", 81), "An\nBinh", "   "} {
		_, err := h.CreateAddress(ctx, addressRequest(name, "0912345678", "1 Le Loi"))
		wantCause(t, err, codes.InvalidArgument, "RECIPIENT_NAME_INVALID", map[string]string{"limit": "80"})
	}
	for _, street := range []string{strings.Repeat("a", 201), "1 Le Loi\tP2"} {
		_, err := h.CreateAddress(ctx, addressRequest("An", "0912345678", street))
		wantCause(t, err, codes.InvalidArgument, "STREET_INVALID", map[string]string{"limit": "200"})
	}
}

func TestStaffRefusalsNameTheirCause(t *testing.T) {
	e := newStaffRPC(t)
	owner := "admin-1"
	buyerOwner := e.account(t, "sells", "admin", "seller")
	phone := storetest.Phone("active")
	e.member(t, phone)
	gone := e.member(t, storetest.Phone("gone")).GetMember().GetUserId()
	active := e.member(t, storetest.Phone("other")).GetMember().GetUserId()
	e.group(t, "vouchers", "voucher.view")
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: gone}); err != nil {
		t.Fatalf("EndStaff: %v", err)
	}

	_, err := e.c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: phone, DisplayName: "An"})
	wantCause(t, err, codes.AlreadyExists, "ACCOUNT_EXISTS", nil)
	_, err = e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "Vouchers", Permissions: []string{"voucher.view"}})
	wantCause(t, err, codes.AlreadyExists, "GROUP_NAME_TAKEN", nil)
	_, err = e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: active, GroupIds: []string{"nothing"}})
	wantCause(t, err, codes.InvalidArgument, "GROUP_UNKNOWN", nil)
	_, err = e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: owner})
	wantCause(t, err, codes.FailedPrecondition, "STAFF_IS_OWNER", nil)
	_, err = e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: gone})
	wantCause(t, err, codes.FailedPrecondition, "EMPLOYMENT_ENDED", nil)
	_, err = e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: active})
	wantCause(t, err, codes.FailedPrecondition, "EMPLOYMENT_NOT_ENDED", nil)
	_, err = e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: owner})
	wantCause(t, err, codes.FailedPrecondition, "OWN_PASSWORD_RESET", nil)
	_, err = e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: gone, Owner: true})
	wantCause(t, err, codes.FailedPrecondition, "OWNER_NOT_ELIGIBLE", nil)
	_, err = e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: buyerOwner, Owner: false})
	wantCause(t, err, codes.FailedPrecondition, "OWNER_SHOPS", nil)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET status = 'banned' WHERE id = $1`, buyerOwner); err != nil {
		t.Fatal(err)
	}
	_, err = e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: owner, Owner: false})
	wantCause(t, err, codes.FailedPrecondition, "LAST_OWNER", nil)
	_, err = e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: gone})
	wantCause(t, err, codes.FailedPrecondition, "EMPLOYMENT_ENDED", nil)
}

func TestStaffInputLimitsNameTheLimit(t *testing.T) {
	e := newStaffRPC(t)
	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: storetest.Phone("long"), DisplayName: strings.Repeat("a", 101)})
	wantCause(t, err, codes.InvalidArgument, "STAFF_NAME_INVALID", map[string]string{"limit": "100"})
	_, err = e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: strings.Repeat("a", 61), Permissions: []string{"voucher.view"}})
	wantCause(t, err, codes.InvalidArgument, "GROUP_NAME_INVALID", map[string]string{"limit": "60"})
	_, err = e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "n", Description: strings.Repeat("a", 301), Permissions: []string{"voucher.view"}})
	wantCause(t, err, codes.InvalidArgument, "GROUP_DESCRIPTION_TOO_LONG", map[string]string{"limit": "300"})
	groups := make([]string, 21)
	for i := range groups {
		groups[i] = strings.Repeat("g", i+1)
	}
	_, err = e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: "x", GroupIds: groups})
	wantCause(t, err, codes.InvalidArgument, "GROUP_LIMIT", map[string]string{"limit": "20"})
}

func TestStatusRefusalsNameTheTarget(t *testing.T) {
	e := newAccEnv(t)
	work := "staff-1"
	if _, err := e.users.Create(context.Background(), store.User{ID: work, Phone: storetest.Phone(work), PasswordHash: "x", Roles: []string{"staff"}}); err != nil {
		t.Fatal(err)
	}
	set := func(id, note string) error {
		_, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
			UserId: id, Status: identityv1.UserStatus_USER_STATUS_SUSPENDED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SPAM,
			Note: note, Until: timestamppb.New(accNow.Add(time.Hour)),
		})
		return err
	}
	wantCause(t, set(e.adminID, ""), codes.FailedPrecondition, "OWN_STATUS", nil)
	wantCause(t, set(work, ""), codes.FailedPrecondition, "WORK_ACCOUNT_TARGET", nil)
	wantCause(t, set(work, strings.Repeat("a", 501)), codes.InvalidArgument, "STATUS_NOTE_TOO_LONG", map[string]string{"limit": "500"})
}

func TestAnEmptyRecipientFieldNamesItsCause(t *testing.T) {
	h, ctx := addressCaller()
	for _, c := range []struct {
		name, phone, street, reason string
		metadata                    map[string]string
	}{
		{"", "0912345678", "1 Le Loi", "RECIPIENT_NAME_INVALID", map[string]string{"limit": "80"}},
		{"An", "", "1 Le Loi", "PHONE_INVALID", nil},
		{"An", "0912345678", "", "STREET_INVALID", map[string]string{"limit": "200"}},
	} {
		_, err := h.CreateAddress(ctx, addressRequest(c.name, c.phone, c.street))
		wantCause(t, err, codes.InvalidArgument, c.reason, c.metadata)
	}
}
