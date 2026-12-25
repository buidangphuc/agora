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

const xuService = "platform.promotion.v1.XuService/"

func callXu(t *testing.T, method string, signedIn bool, scopes ...string) (int, int) {
	t.Helper()
	down, clients := newDownUpstream(t)
	key, verifier := jwksVerifier(t)
	e := edge.NewEdge(verifier, []string{"listing.read"}, 30*time.Second, 0, 100000, 100000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/"+xuService+method, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if signedIn {
		req.Header.Set("Authorization", "Bearer "+(&cockpitFixture{key: key}).token(t, scopes...))
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode, down.callsTo(xuService + method)
}

func TestXuCallsOfAVisitorAreRefused(t *testing.T) {
	for _, method := range []string{"CheckIn", "GetMyXu", "ListMyXuEntries", "GetXuLiability"} {
		if code, calls := callXu(t, method, false); code != http.StatusUnauthorized || calls != 0 {
			t.Errorf("%s of a visitor = %d with %d upstream calls, want 401 with none", method, code, calls)
		}
	}
}

func TestXuCallsNeedNoScopeExceptTheReport(t *testing.T) {
	for _, method := range []string{"CheckIn", "GetMyXu", "ListMyXuEntries"} {
		if _, calls := callXu(t, method, true); calls != 1 {
			t.Errorf("%s of a signed-in user reached promotion %d times, want 1", method, calls)
		}
	}
	if code, calls := callXu(t, "GetXuLiability", true, "admin"); code != http.StatusForbidden || calls != 0 {
		t.Errorf("GetXuLiability without promotion.admin = %d with %d upstream calls, want 403 with none", code, calls)
	}
	if _, calls := callXu(t, "GetXuLiability", true, "admin", "promotion.admin"); calls != 1 {
		t.Errorf("GetXuLiability with promotion.admin reached promotion %d times, want 1", calls)
	}
}
