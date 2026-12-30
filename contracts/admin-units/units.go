package adminunits

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type Ward struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type Region string

const (
	RegionNorth   Region = "north"
	RegionCentral Region = "central"
	RegionSouth   Region = "south"
)

type Province struct {
	Province identityv1.Province `json:"-"`
	Code     string              `json:"code"`
	Name     string              `json:"name"`
	Type     string              `json:"type"`
	Region   Region              `json:"region"`
	Wards    []Ward              `json:"wards"`
}

type units struct {
	Provinces []Province `json:"provinces"`

	names   map[identityv1.Province]string
	regions map[identityv1.Province]Region
	wards   map[identityv1.Province]map[string]string
}

//go:embed units.json
var raw []byte

var wardCode = regexp.MustCompile(`^[0-9]{5}$`)

var listed = mustParse(raw)

func Provinces() []Province { return listed.Provinces }

func HasProvince(p identityv1.Province) bool { return listed.names[p] != "" }

func ProvinceName(p identityv1.Province) string { return listed.names[p] }

func RegionOf(p identityv1.Province) Region { return listed.regions[p] }

func HasWard(p identityv1.Province, code string) bool { return WardName(p, code) != "" }

func WardName(p identityv1.Province, code string) string { return listed.wards[p][code] }

func Check(data []byte) error {
	_, err := parse(data)
	return err
}

func mustParse(data []byte) *units {
	u, err := parse(data)
	if err != nil {
		panic(err)
	}
	return u
}

func parse(data []byte) (*units, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	u := &units{
		names:   map[identityv1.Province]string{},
		regions: map[identityv1.Province]Region{},
		wards:   map[identityv1.Province]map[string]string{},
	}
	if err := dec.Decode(u); err != nil {
		return nil, fmt.Errorf("admin units: %w", err)
	}
	seen := map[string]bool{}
	for i := range u.Provinces {
		p := &u.Provinces[i]
		number, err := strconv.ParseInt(p.Code, 10, 32)
		if err != nil || len(p.Code) != 2 {
			return nil, fmt.Errorf("admin units: province code %q is malformed", p.Code)
		}
		p.Province = identityv1.Province(number)
		if _, known := identityv1.Province_name[int32(number)]; !known || number == 0 || u.names[p.Province] != "" {
			return nil, fmt.Errorf("admin units: province %q is repeated or not in the contract", p.Code)
		}
		if blank(p.Name, p.Type) {
			return nil, fmt.Errorf("admin units: province %q has no name or no type", p.Code)
		}
		if p.Region != RegionNorth && p.Region != RegionCentral && p.Region != RegionSouth {
			return nil, fmt.Errorf("admin units: province %q has no region or an unknown one", p.Code)
		}
		wards := make(map[string]string, len(p.Wards))
		for _, w := range p.Wards {
			if seen[w.Code] || !wardCode.MatchString(w.Code) || blank(w.Name, w.Type) {
				return nil, fmt.Errorf("admin units: ward %q is repeated, malformed or has no name or type", w.Code)
			}
			seen[w.Code] = true
			wards[w.Code] = w.Type + " " + w.Name
		}
		u.names[p.Province] = p.Name
		u.regions[p.Province] = p.Region
		u.wards[p.Province] = wards
	}
	return u, nil
}

func blank(texts ...string) bool {
	for _, t := range texts {
		if strings.TrimSpace(t) == "" {
			return true
		}
	}
	return false
}
