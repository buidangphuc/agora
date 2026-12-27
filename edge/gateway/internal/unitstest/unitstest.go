// Package unitstest reads the gateway upstreams from units.yaml for tests.
package unitstest

import (
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Upstreams returns the upstream name of each UPSTREAM_*_ADDR setting that the gateway calls in a units map.
func Upstreams(t testing.TB, unitsYAML []byte) []string {
	t.Helper()
	var doc struct {
		Units map[string]struct {
			Calls map[string][]string `yaml:"calls"`
		} `yaml:"units"`
	}
	if err := yaml.Unmarshal(unitsYAML, &doc); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, settings := range doc.Units["gateway"].Calls {
		for _, s := range settings {
			name, prefixed := strings.CutPrefix(s, "UPSTREAM_")
			name, suffixed := strings.CutSuffix(name, "_ADDR")
			if prefixed && suffixed {
				names = append(names, strings.ToLower(name))
			}
		}
	}
	if len(names) == 0 {
		t.Fatal("units.yaml names no upstream of the gateway")
	}
	slices.Sort(names)
	return names
}

// Map returns the units.yaml of the repository, for a test two folders under edge/gateway.
func Map(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../units.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
