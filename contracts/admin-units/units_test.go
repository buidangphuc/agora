package adminunits_test

import (
	"reflect"
	"strings"
	"testing"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	haNoi  = identityv1.Province_PROVINCE_HA_NOI
	daNang = identityv1.Province_PROVINCE_DA_NANG
)

var plain = strings.NewReplacer(
	"à", "a", "á", "a", "ạ", "a", "ả", "a", "ã", "a", "â", "a", "ầ", "a", "ấ", "a", "ậ", "a", "ẩ", "a", "ẫ", "a",
	"ă", "a", "ằ", "a", "ắ", "a", "ặ", "a", "ẳ", "a", "ẵ", "a", "è", "e", "é", "e", "ẹ", "e", "ẻ", "e", "ẽ", "e",
	"ê", "e", "ề", "e", "ế", "e", "ệ", "e", "ể", "e", "ễ", "e", "ì", "i", "í", "i", "ị", "i", "ỉ", "i", "ĩ", "i",
	"ò", "o", "ó", "o", "ọ", "o", "ỏ", "o", "õ", "o", "ô", "o", "ồ", "o", "ố", "o", "ộ", "o", "ổ", "o", "ỗ", "o",
	"ơ", "o", "ờ", "o", "ớ", "o", "ợ", "o", "ở", "o", "ỡ", "o", "ù", "u", "ú", "u", "ụ", "u", "ủ", "u", "ũ", "u",
	"ư", "u", "ừ", "u", "ứ", "u", "ự", "u", "ử", "u", "ữ", "u", "ỳ", "y", "ý", "y", "ỵ", "y", "ỷ", "y", "ỹ", "y",
	"đ", "d", " ", "_",
)

func TestProvinceEnumIsTheListOfProvinces(t *testing.T) {
	listed := map[identityv1.Province]bool{}
	for _, p := range adminunits.Provinces() {
		listed[p.Province] = true
		want := "PROVINCE_" + strings.ToUpper(plain.Replace(strings.ToLower(p.Name)))
		if got := p.Province.String(); got != want {
			t.Errorf("code %d is %s in the contract, want %s for %q", p.Province, got, want, p.Name)
		}
	}
	if len(listed) != 34 {
		t.Errorf("%d provinces, want 34", len(listed))
	}
	for n := range identityv1.Province_name {
		if p := identityv1.Province(n); listed[p] == (p == identityv1.Province_PROVINCE_UNSPECIFIED) {
			t.Errorf("%s: listed = %v", p, listed[p])
		}
	}
}

func TestWardLookup(t *testing.T) {
	if got := adminunits.ProvinceName(haNoi); got != "Hà Nội" {
		t.Errorf("ProvinceName = %q", got)
	}
	if got := adminunits.WardName(haNoi, "00004"); got != "Phường Ba Đình" {
		t.Errorf("WardName = %q", got)
	}
	for _, tc := range []struct {
		province identityv1.Province
		ward     string
	}{{haNoi, ""}, {haNoi, "4"}, {haNoi, "99999"}, {daNang, "00004"}, {0, "00004"}, {2, "00004"}} {
		if adminunits.HasWard(tc.province, tc.ward) || adminunits.WardName(tc.province, tc.ward) != "" {
			t.Errorf("ward %q is known in province %d", tc.ward, tc.province)
		}
	}
	for _, p := range []identityv1.Province{0, 2, -1, 99} {
		if adminunits.HasProvince(p) || adminunits.ProvinceName(p) != "" {
			t.Errorf("province %d is known", p)
		}
	}
}

func TestEveryWardHasExactlyOneProvince(t *testing.T) {
	provinces := adminunits.Provinces()
	wards := 0
	for _, own := range provinces {
		for _, w := range own.Wards {
			wards++
			for _, p := range provinces {
				if got, want := adminunits.HasWard(p.Province, w.Code), p.Province == own.Province; got != want {
					t.Errorf("HasWard(%s, %s) = %v, want %v", p.Province, w.Code, got, want)
				}
			}
		}
	}
	if wards != 3321 {
		t.Errorf("%d wards, want 3321", wards)
	}
}

func TestParseRefusesBrokenUnits(t *testing.T) {
	const ok = `{"provinces":[{"code":"01","name":"Hà Nội","type":"Thành phố","region":"north","wards":[{"code":"00004","name":"Ba Đình","type":"Phường"}]},{"code":"48","name":"Đà Nẵng","type":"Thành phố","region":"central","wards":[{"code":"20333","name":"Hoàng Sa","type":"Đặc khu"}]}]}`
	if err := adminunits.Check([]byte(ok)); err != nil {
		t.Fatalf("valid units: %v", err)
	}
	for name, change := range map[string][3]string{
		"repeated ward":       {`"20333"`, `"00004"`, "00004"},
		"repeated province":   {`"code":"48"`, `"code":"01"`, "01"},
		"unknown province":    {`"code":"48"`, `"code":"02"`, "02"},
		"malformed province":  {`"code":"48"`, `"code":"x"`, "x"},
		"malformed ward":      {`"20333"`, `"2033"`, "2033"},
		"ward without a name": {`"Hoàng Sa"`, `" "`, "20333"},
		"province no name":    {`"Đà Nẵng"`, `""`, "48"},
		"no type":             {`"Đặc khu"`, `""`, "20333"},
		"unknown field":       {`"wards"`, `"ward"`, "ward"},
	} {
		err := adminunits.Check([]byte(strings.Replace(ok, change[0], change[1], 1)))
		if err == nil || !strings.Contains(err.Error(), change[2]) {
			t.Errorf("%s: err = %v, want one that names %q", name, err, change[2])
		}
	}
}

func TestRegionOfEveryProvince(t *testing.T) {
	want := map[adminunits.Region][]string{
		adminunits.RegionNorth:   {"01", "04", "08", "11", "12", "14", "15", "19", "20", "22", "24", "25", "31", "33", "37"},
		adminunits.RegionCentral: {"38", "40", "42", "44", "46", "48", "51", "52", "56", "66", "68"},
		adminunits.RegionSouth:   {"75", "79", "80", "82", "86", "91", "92", "96"},
	}
	got := map[adminunits.Region][]string{}
	for _, p := range adminunits.Provinces() {
		if r := adminunits.RegionOf(p.Province); r != p.Region {
			t.Errorf("RegionOf(%s) = %q, want %q", p.Province, r, p.Region)
		}
		got[p.Region] = append(got[p.Region], p.Code)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("regions = %v, want %v", got, want)
	}
	for _, p := range []identityv1.Province{0, 2, -1, 99} {
		if r := adminunits.RegionOf(p); r != "" {
			t.Errorf("RegionOf(%d) = %q, want none", p, r)
		}
	}
}

func TestDataWithoutAKnownRegionIsRefused(t *testing.T) {
	const ok = `{"provinces":[{"code":"48","name":"Đà Nẵng","type":"Thành phố","region":"central","wards":[]}]}`
	if err := adminunits.Check([]byte(ok)); err != nil {
		t.Fatalf("valid units: %v", err)
	}
	for name, region := range map[string]string{"no region": "", "unknown region": `"region":"west",`} {
		err := adminunits.Check([]byte(strings.Replace(ok, `"region":"central",`, region, 1)))
		if err == nil || !strings.Contains(err.Error(), `"48"`) {
			t.Errorf("%s: err = %v, want one that names 48", name, err)
		}
	}
}
