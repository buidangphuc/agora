package rpc

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func sharedList(t *testing.T, name string) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../../../contracts/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestTheFeaturesAndCriteriaAreTheSharedLists(t *testing.T) {
	for name, got := range map[string][]string{"assistant-features.json": features, "judge-criteria.json": criteria} {
		if want := sharedList(t, name); !slices.Equal(got, want) {
			t.Errorf("%s: eval holds %v, the list is %v", name, got, want)
		}
	}
}
