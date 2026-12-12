package app

import (
	"testing"

	"github.com/buidangphuc/team-gateway/internal/config"
)

func TestEveryConfiguredUpstreamIsDialled(t *testing.T) {
	u := config.Upstream{AuditAddr: "team-audit-svc:50066", EvalAddr: "team-eval:50067", AIAddr: "team-ai-svc:50060"}
	got := map[string]string{}
	for _, a := range upstreamAddrs(u) {
		got[a.Name] = a.Address
	}
	for name, want := range map[string]string{"eval": "team-eval:50067", "audit": "team-audit-svc:50066", "ai": "team-ai-svc:50060"} {
		if got[name] != want {
			t.Errorf("upstream %q dialled at %q, want %q", name, got[name], want)
		}
	}
	if len(got) != 17 {
		t.Errorf("dialled %d upstreams, want 17 (one per UPSTREAM_*_ADDR)", len(got))
	}
}
