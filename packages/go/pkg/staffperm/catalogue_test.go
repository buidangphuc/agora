package staffperm_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type entry struct {
	Name      string `json:"name"`
	Area      string `json:"area"`
	Sensitive bool   `json:"sensitive"`
	OwnerOnly bool   `json:"owner_only"`
	View      string `json:"view"`
}

func TestCatalogueEqualsTheContractFile(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/testdata/staff-permissions.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared struct {
		Permissions []entry `json:"permissions"`
	}
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	var got []entry
	for _, p := range staffperm.Permissions() {
		got = append(got, entry(p))
	}
	if !slices.Equal(got, shared.Permissions) {
		t.Errorf("Permissions = %v, want %v", got, shared.Permissions)
	}
	var names []string
	for _, p := range shared.Permissions {
		names = append(names, p.Name)
	}
	if !slices.IsSorted(names) || !slices.Equal(staffperm.All(), names) {
		t.Errorf("All = %v, want the sorted names %v", staffperm.All(), names)
	}
}

func TestGrantableAndViewOf(t *testing.T) {
	for _, name := range []string{"", "admin", "voucher.fly", "Voucher.view", "voucher.view "} {
		if staffperm.Known(name) || staffperm.Grantable(name) {
			t.Errorf("%q is known or grantable", name)
		}
	}
	if !staffperm.Known(staffperm.StaffManage) || staffperm.Grantable(staffperm.StaffManage) {
		t.Error("staff.manage must be known and not grantable")
	}
	if !staffperm.Grantable(staffperm.VoucherEdit) || staffperm.ViewOf(staffperm.VoucherEdit) != staffperm.VoucherView {
		t.Error("voucher.edit must be grantable and need voucher.view")
	}
	if staffperm.ViewOf(staffperm.CampaignView) != "" || staffperm.ViewOf("nothing") != "" {
		t.Error("a view permission and an unknown name need nothing")
	}
}
