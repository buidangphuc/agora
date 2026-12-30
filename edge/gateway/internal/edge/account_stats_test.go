package edge_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
)

const accountStatsPath = "/platform.identity.v1.AccountAdminService/GetAccountStats"

func TestGetAccountStatsIsAdminOnlyAtTheEdge(t *testing.T) {
	up, fix := &accountAdminUpstream{}, newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{AccountAdmin: up}, fix.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	e := &emailEdge{fix: fix, srv: srv}
	for name, c := range map[string]struct {
		auth string
		code int
	}{
		"anonymous": {"", http.StatusUnauthorized}, "seller": {"Bearer " + fix.token(t, "listing.write"), http.StatusForbidden},
	} {
		if code, out := e.post(t, accountStatsPath, `{}`, c.auth, nil); code != c.code {
			t.Errorf("%s = %d %s, want %d", name, code, out, c.code)
		}
	}
	if n := up.listCalls.Load(); n != 0 {
		t.Fatalf("identity got %d refused calls", n)
	}
	code, out := e.post(t, accountStatsPath, `{"weeks":4}`, "Bearer "+fix.token(t, "insight.view"), nil)
	if code != http.StatusOK || !strings.Contains(out, `"newAccounts":"7"`) {
		t.Fatalf("admin = %d %s", code, out)
	}
}
