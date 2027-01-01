package edge_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestTheOldScopesOpenNothing(t *testing.T) {
	old := []string{"admin", "order.admin", "promotion.admin"}
	call := edgeWithCountingUpstream(t)
	procedures := edge.GatedProcedures()
	if len(procedures) == 0 {
		t.Fatal("no gated procedure")
	}
	for _, procedure := range procedures {
		requireRefused(t, call, strings.TrimPrefix(procedure, "/"), "old scopes", old, http.StatusForbidden)
	}

	f := newCockpitFixture(t)
	var promHits atomic.Int32
	prom := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { promHits.Add(1) }))
	t.Cleanup(prom.Close)
	analytics := &fakeAnalytics{}
	cockpit := f.handler(edge.CockpitConfig{PrometheusURL: prom.URL, JaegerQueryURL: prom.URL}, analytics)
	mux := edge.NewMux(&upstream.Clients{}, f.edge, noPub{}, edge.CockpitConfig{}, slog.New(slog.DiscardHandler))
	for who, token := range map[string]string{
		"old scopes":                    f.token(t, old...),
		"service with the insight name": f.tokenFor(t, "svc-1", "service", staffperm.InsightView),
	} {
		if w := f.get(cockpit, "Bearer "+token); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "insufficient_scope: insight.view required") {
			t.Errorf("cockpit by %s = %d %s, want 403", who, w.Code, w.Body.String())
		}
		if code, body, _ := sse(mux, "ops:orders", bearer(token)); code != http.StatusForbidden || !strings.Contains(body, "insufficient_scope: insight.view required") {
			t.Errorf("ops room by %s = %d %s, want 403", who, code, body)
		}
	}
	if promHits.Load() != 0 || analytics.calls.Load() != 0 {
		t.Errorf("upstreams received %d and %d calls, want none", promHits.Load(), analytics.calls.Load())
	}
}

func TestAServiceWithAStaffNameIsRefused(t *testing.T) {
	f := newCockpitFixture(t)
	up := &reviewUpstream{}
	payment := &payoutUpstream{}
	mux := edge.NewMux(&upstream.Clients{Referral: up, Payment: payment}, f.edge, noPub{}, edge.CockpitConfig{}, slog.New(slog.DiscardHandler))
	req := httptest.NewRequest(http.MethodPost, listHeldPath, strings.NewReader(listHeldBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.tokenFor(t, "svc-1", "service", staffperm.ReferralView))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || up.lists.Load() != 0 {
		t.Errorf("service = %d with %d upstream calls, want 403 with none", w.Code, up.lists.Load())
	}

	for method, permission := range map[string]string{
		"CreateAdjustment":        staffperm.WalletAdjust,
		"ListAdjustments":         staffperm.WalletAdjust,
		"ListReconciliationItems": staffperm.WalletAdjust,
		"ListSellerDebts":         staffperm.WalletView,
	} {
		req := httptest.NewRequest(http.MethodPost, "/platform.payment.v1.PaymentService/"+method, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.tokenFor(t, "svc-1", "service", permission))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden || payment.money.Load() != 0 {
			t.Errorf("%s by a service = %d with %d upstream calls, want 403 with none", method, w.Code, payment.money.Load())
		}
	}
}
