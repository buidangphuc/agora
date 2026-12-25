package rpc_test

import (
	"context"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestAddressHandler(t *testing.T) {
	repo := storetest.NewInMemoryAddressRepository()
	h := rpc.NewAddressHandler(repo, nil)

	principal := &commonv1.Principal{
		Id:     "user_addr_1",
		Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
		Scopes: []string{"identity:read", "identity:write"},
	}
	ctx := withPrincipal(context.Background(), principal)

	t.Run("Create and List Addresses", func(t *testing.T) {
		createRes, err := h.CreateAddress(ctx, &identityv1.CreateAddressRequest{
			RecipientName: "Nguyen Van A",
			Phone:         "0912345678",
			Province:      identityv1.Province_PROVINCE_HA_NOI,
			WardCode:      "00004",
			Street:        "18 Trang Tien",
			IsDefault:     true,
		})
		if err != nil {
			t.Fatalf("unexpected error creating address: %v", err)
		}
		if createRes.Address.RecipientName != "Nguyen Van A" {
			t.Errorf("expected Nguyen Van A, got %s", createRes.Address.RecipientName)
		}

		listRes, err := h.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
		if err != nil {
			t.Fatalf("unexpected error listing addresses: %v", err)
		}
		if len(listRes.Addresses) != 1 {
			t.Fatalf("expected 1 address, got %d", len(listRes.Addresses))
		}

		// Update address
		updateRes, err := h.UpdateAddress(ctx, &identityv1.UpdateAddressRequest{
			Id:            createRes.Address.Id,
			RecipientName: "Nguyen Van B",
			Phone:         "0987654321",
			Province:      identityv1.Province_PROVINCE_HA_NOI,
			WardCode:      "00004",
			Street:        "100 Kim Ma",
			IsDefault:     true,
		})
		if err != nil {
			t.Fatalf("unexpected error updating address: %v", err)
		}
		if updateRes.Address.RecipientName != "Nguyen Van B" {
			t.Errorf("expected Nguyen Van B")
		}

		// Set default
		setDefaultRes, err := h.SetDefaultAddress(ctx, &identityv1.SetDefaultAddressRequest{
			Id: createRes.Address.Id,
		})
		if err != nil {
			t.Fatalf("unexpected error setting default address: %v", err)
		}
		if !setDefaultRes.Address.IsDefault {
			t.Errorf("expected isDefault true")
		}

		// Delete address
		_, err = h.DeleteAddress(ctx, &identityv1.DeleteAddressRequest{
			Id: createRes.Address.Id,
		})
		if err != nil {
			t.Fatalf("unexpected error deleting address: %v", err)
		}
	})
}

func TestListAddressesReturnsOnlyTheCallersOwn(t *testing.T) {
	h := rpc.NewAddressHandler(storetest.NewInMemoryAddressRepository(), nil)
	as := func(id string) context.Context {
		return withPrincipal(context.Background(), &commonv1.Principal{Id: id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER})
	}
	created, err := h.CreateAddress(as("buyer-b2"), &identityv1.CreateAddressRequest{RecipientName: "B2", Phone: "0912345678", Street: "1 Le Loi", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004"})
	if err != nil {
		t.Fatalf("CreateAddress: %v", err)
	}
	other, err := h.ListAddresses(as("buyer-b1"), &identityv1.ListAddressesRequest{})
	if err != nil {
		t.Fatalf("ListAddresses: %v", err)
	}
	if n := len(other.GetAddresses()); n != 0 {
		t.Fatalf("buyer-b1 sees %d addresses of buyer-b2", n)
	}
	own, err := h.ListAddresses(as("buyer-b2"), &identityv1.ListAddressesRequest{})
	if err != nil || len(own.GetAddresses()) != 1 || own.GetAddresses()[0].GetId() != created.GetAddress().GetId() {
		t.Fatalf("owner list = %v, %v", own.GetAddresses(), err)
	}
}

func TestUpdateAddressMovesTheOnlyDefaultFlag(t *testing.T) {
	h := rpc.NewAddressHandler(storetest.NewInMemoryAddressRepository(), nil)
	ctx := withPrincipal(context.Background(), &commonv1.Principal{Id: "buyer-default", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER})
	create := func(isDefault bool) string {
		t.Helper()
		res, err := h.CreateAddress(ctx, &identityv1.CreateAddressRequest{RecipientName: "R", Phone: "0912345678", Street: "1 Le Loi", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", IsDefault: isDefault})
		if err != nil {
			t.Fatalf("CreateAddress: %v", err)
		}
		return res.GetAddress().GetId()
	}
	first, second := create(true), create(false)

	for _, step := range []struct {
		id        string
		isDefault bool
		want      []string
	}{
		{second, true, []string{second}},
		{first, false, []string{second}},
		{first, true, []string{first}},
		{first, false, nil},
	} {
		if _, err := h.UpdateAddress(ctx, &identityv1.UpdateAddressRequest{Id: step.id, RecipientName: "R", Phone: "0912345678", Street: "1 Le Loi", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", IsDefault: step.isDefault}); err != nil {
			t.Fatalf("UpdateAddress: %v", err)
		}
		list, err := h.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
		if err != nil {
			t.Fatalf("ListAddresses: %v", err)
		}
		var defaults []string
		for _, a := range list.GetAddresses() {
			if a.GetIsDefault() {
				defaults = append(defaults, a.GetId())
			}
		}
		if !slices.Equal(defaults, step.want) {
			t.Fatalf("defaults after setting is_default=%t = %v, want %v", step.isDefault, defaults, step.want)
		}
	}
}
