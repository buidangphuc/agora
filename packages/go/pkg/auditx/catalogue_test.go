package auditx_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func TestTheCatalogueIsTheSharedList(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/testdata/audit-catalogue.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared struct {
		Actions     []string `json:"actions"`
		TargetTypes []string `json:"target_types"`
	}
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	if got := auditx.Actions(); !slices.Equal(got, shared.Actions) {
		t.Errorf("Actions = %v, want %v", got, shared.Actions)
	}
	if got := auditx.TargetTypes(); !slices.Equal(got, shared.TargetTypes) {
		t.Errorf("TargetTypes = %v, want %v", got, shared.TargetTypes)
	}
}

func TestAnUnknownNameIsNotInTheCatalogue(t *testing.T) {
	for _, name := range []string{"", "kyc", "KYC.review", "kyc.review ", "listing"} {
		if auditx.KnownAction(name) {
			t.Errorf("KnownAction(%q) = true", name)
		}
	}
	for _, name := range []string{"", "kyc", "Listing", "listing ", "kyc.review"} {
		if auditx.KnownTargetType(name) {
			t.Errorf("KnownTargetType(%q) = true", name)
		}
	}
	if !auditx.KnownAction("kyc.review") || !auditx.KnownTargetType("kyc_submission") {
		t.Error("a name of the catalogue is unknown")
	}
}
