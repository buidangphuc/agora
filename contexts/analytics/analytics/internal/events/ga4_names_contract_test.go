package events_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func TestTheSharedGA4NamesCoverEveryEventType(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/ga4-event-names.json")
	if err != nil {
		t.Fatal(err)
	}
	var names map[string]string
	if err := json.Unmarshal(raw, &names); err != nil {
		t.Fatal(err)
	}
	var stored []string
	for number := range analyticsv1.EventType_name {
		if number != 0 {
			stored = append(stored, string(recordForType(t, analyticsv1.EventType(number), nil).EventType))
		}
	}
	slices.Sort(stored)
	if want := slices.Sorted(maps.Keys(names)); !slices.Equal(stored, want) {
		t.Fatalf("stored event types = %v, want %v", stored, want)
	}
}
