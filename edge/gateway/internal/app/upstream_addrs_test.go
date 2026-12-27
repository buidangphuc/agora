package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/edge/gateway/internal/config"
	"github.com/buidangphuc/agora/edge/gateway/internal/unitstest"
)

func TestEveryConfiguredUpstreamIsDialled(t *testing.T) {
	u := config.Upstream{AuditAddr: "audit:50066", EvalAddr: "eval:50067", AIAddr: "ai:50060"}
	got := map[string]string{}
	for _, a := range upstreamAddrs(u) {
		got[a.Name] = a.Address
	}
	for name, want := range map[string]string{"eval": "eval:50067", "audit": "audit:50066", "ai": "ai:50060"} {
		if got[name] != want {
			t.Errorf("upstream %q dialled at %q, want %q", name, got[name], want)
		}
	}
	if missing := undialled(unitstest.Upstreams(t, unitstest.Map(t)), got); len(missing) != 0 {
		t.Errorf("units.yaml names upstreams that are not dialled: %v", missing)
	}
	if want := unitstest.Upstreams(t, unitstest.Map(t)); len(got) != len(want) {
		t.Errorf("dialled %d upstreams, units.yaml names %d: %v", len(got), len(want), want)
	}
}

func TestAnUpstreamThatIsNotDialledIsNamed(t *testing.T) {
	grown := strings.Replace(string(unitstest.Map(t)), "[UPSTREAM_AUDIT_ADDR]\n      chat:",
		"[UPSTREAM_AUDIT_ADDR]\n      made-up: [UPSTREAM_MADEUP_ADDR]\n      chat:", 1)
	dialled := map[string]string{}
	for _, a := range upstreamAddrs(config.Upstream{}) {
		dialled[a.Name] = a.Address
	}
	if got := undialled(unitstest.Upstreams(t, []byte(grown)), dialled); !slices.Equal(got, []string{"madeup"}) {
		t.Errorf("undialled = %v, want [madeup]", got)
	}
}

func undialled(want []string, dialled map[string]string) []string {
	var missing []string
	for _, name := range want {
		if _, ok := dialled[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing
}
