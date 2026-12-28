package edge_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
)

func TestSellerFlagsNeedTheAdminScope(t *testing.T) {
	down, clients := newDownUpstream(t)
	key, verifier := jwksVerifier(t)
	f := &cockpitFixture{key: key}
	e := edge.NewEdge(verifier, []string{"listing.read"}, time.Second, 0, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	call := func(method, token string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/"+method, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	for _, method := range []string{"platform.order.v1.OrderService/ListSellerCodFlags", "platform.order.v1.OrderService/ResolveSellerCodFlag"} {
		if code := call(method, ""); code != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d, want 401", method, code)
		}
		if code := call(method, f.token(t, "listing.read", "listing.write", "order.write")); code != http.StatusForbidden {
			t.Errorf("seller %s = %d, want 403", method, code)
		}
		if n := down.callsTo(method); n != 0 {
			t.Errorf("%s reached order %d times without the admin scope", method, n)
		}
		permission := "cod_flag.view"
		if strings.HasSuffix(method, "ResolveSellerCodFlag") {
			permission = "cod_flag.decide"
		}
		if call(method, f.token(t, permission)); down.callsTo(method) != 1 {
			t.Errorf("%s with %s reached order %d times, want 1", method, permission, down.callsTo(method))
		}
	}
}
