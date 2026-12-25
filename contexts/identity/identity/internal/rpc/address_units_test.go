package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func addressUnitsEnv() (*rpc.AddressHandler, context.Context) {
	h := rpc.NewAddressHandler(storetest.NewInMemoryAddressRepository(), nil)
	return h, withPrincipal(context.Background(), &commonv1.Principal{Id: "u-units", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER})
}

func TestAddressIsNamedFromItsCodes(t *testing.T) {
	h, ctx := addressUnitsEnv()
	created, err := h.CreateAddress(ctx, &identityv1.CreateAddressRequest{
		RecipientName: "A", Phone: "0912345678", Street: "1 Phan Dinh Phung", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004",
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := h.UpdateAddress(ctx, &identityv1.UpdateAddressRequest{
		Id: created.GetAddress().GetId(), RecipientName: "A", Phone: "0912345678", Street: "2 Le Loi",
		Province: identityv1.Province_PROVINCE_HO_CHI_MINH,
		WardCode: "26740",
	})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := h.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
	if err != nil || len(listed.GetAddresses()) != 1 {
		t.Fatalf("list = %v, %v", listed, err)
	}
	for _, tc := range []struct {
		got            *identityv1.Address
		province       identityv1.Province
		code, pn, name string
	}{
		{created.GetAddress(), identityv1.Province_PROVINCE_HA_NOI, "00004", "Hà Nội", "Phường Ba Đình"},
		{updated.GetAddress(), identityv1.Province_PROVINCE_HO_CHI_MINH, "26740", "Hồ Chí Minh", "Phường Sài Gòn"},
		{listed.GetAddresses()[0], identityv1.Province_PROVINCE_HO_CHI_MINH, "26740", "Hồ Chí Minh", "Phường Sài Gòn"},
	} {
		if tc.got.GetProvince() != tc.province || tc.got.GetWardCode() != tc.code || tc.got.GetProvinceName() != tc.pn || tc.got.GetWardName() != tc.name {
			t.Errorf("units = %v, want %s %s %q %q", tc.got, tc.province, tc.code, tc.pn, tc.name)
		}
	}
}

func TestAddressUnitsRefused(t *testing.T) {
	h, ctx := addressUnitsEnv()
	created, err := h.CreateAddress(ctx, &identityv1.CreateAddressRequest{
		RecipientName: "A", Phone: "0912345678", Street: "s", Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004",
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, units := range map[string]struct {
		province identityv1.Province
		ward     string
	}{
		"no province":            {0, "00004"},
		"unknown province":       {2, "00004"},
		"no ward":                {identityv1.Province_PROVINCE_HA_NOI, ""},
		"unknown ward":           {identityv1.Province_PROVINCE_HA_NOI, "99999"},
		"ward with spaces":       {identityv1.Province_PROVINCE_HA_NOI, " 00004"},
		"ward of another region": {identityv1.Province_PROVINCE_DA_NANG, "00004"},
	} {
		_, createErr := h.CreateAddress(ctx, &identityv1.CreateAddressRequest{RecipientName: "A", Phone: "1", Street: "s", Province: units.province, WardCode: units.ward})
		_, updateErr := h.UpdateAddress(ctx, &identityv1.UpdateAddressRequest{Id: created.GetAddress().GetId(), RecipientName: "B", Phone: "1", Street: "s", Province: units.province, WardCode: units.ward})
		if status.Code(createErr) != codes.InvalidArgument || status.Code(updateErr) != codes.InvalidArgument {
			t.Errorf("%s: create %v, update %v, want InvalidArgument", name, createErr, updateErr)
		}
	}
	listed, err := h.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
	if err != nil || len(listed.GetAddresses()) != 1 || listed.GetAddresses()[0].GetRecipientName() != "A" || listed.GetAddresses()[0].GetWardCode() != "00004" {
		t.Errorf("after the refusals the list is %v, %v", listed, err)
	}
}
