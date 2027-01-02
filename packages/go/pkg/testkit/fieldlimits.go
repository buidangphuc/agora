package testkit

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// FieldLimit is one entry of contracts/testdata/field-limits.json. Unit is
// "characters", "digits", "bytes", "grams", "items" or "VND"; a bound of 0 is
// not published.
type FieldLimit struct {
	Min  int64  `json:"min"`
	Max  int64  `json:"max"`
	Unit string `json:"unit"`
}

// CheckFieldLimits fails the test unless the shared file holds exactly want for
// the fields of context. The keys of want are the field names without the context.
func CheckFieldLimits(t testing.TB, context string, want map[string]FieldLimit) {
	t.Helper()
	_, source, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(source), "../../../../contracts/testdata/field-limits.json"))
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]FieldLimit
	if err := json.Unmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	got := map[string]FieldLimit{}
	for key, limit := range all {
		if field, ok := strings.CutPrefix(key, context+"."); ok {
			got[field] = limit
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("limits of %s: the file has %+v, the service has %+v", context, got, want)
	}
}
