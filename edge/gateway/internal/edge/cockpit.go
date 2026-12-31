package edge

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

// ServiceState is the health word of one cockpit row.
type ServiceState string

const (
	stateHealthy  ServiceState = "HEALTHY"
	stateDegraded ServiceState = "DEGRADED"
	stateIdle     ServiceState = "IDLE"
	stateNoData   ServiceState = "NO_DATA"
	stateUnknown  ServiceState = "UNKNOWN"
)

// ServiceHealth is one cockpit row. RPS is a plain number (an absent rate series
// genuinely means no calls). The latency and error-rate fields are pointers: nil
// serialises to JSON null and means "no sample in the window / source
// unavailable" — never a fabricated 0. Status is one of HEALTHY, DEGRADED, IDLE
// (reachable, no traffic), NO_DATA (no gateway-side series for this row) or
// UNKNOWN (Prometheus unreachable).
type ServiceHealth struct {
	Name       string       `json:"name"`
	Port       int          `json:"port"`
	Status     ServiceState `json:"status"`
	RPS        float64      `json:"rps"`
	P95Latency *float64     `json:"p95_latency_ms"`
	P99Latency *float64     `json:"p99_latency_ms"`
	ErrorRate  *float64     `json:"error_rate"`
}

// CockpitMetricsResponse is the shaped cockpit payload. PrometheusAvailable is
// false when PROMETHEUS_URL is unset/unreachable — consumers must then render an
// unavailable state rather than the (meaningless) zero RPS. TotalOrders24h and
// TotalRevenue24h come from the analytics service's order_facts and are null when it is
// unavailable (never 0-as-real); RecentOrders is empty then. RecentTraces comes
// from the Jaeger query API and is empty when Jaeger is unset/unreachable.
type CockpitMetricsResponse struct {
	Timestamp           string          `json:"timestamp"`
	PrometheusAvailable bool            `json:"prometheus_available"`
	TotalRPS            float64         `json:"total_rps"`
	AvgLatencyMs        *float64        `json:"avg_latency_ms"`
	TotalOrders24h      *int            `json:"total_orders_24h"`
	TotalRevenue24h     *int64          `json:"total_revenue_24h"`
	Services            []ServiceHealth `json:"services"`
	RecentOrders        []RecentOrder   `json:"recent_orders"`
	RecentTraces        []TraceSummary  `json:"recent_traces"`
	// TrackingQuality is the analytics service's 24h tracking data-quality report, null
	// when the analytics service cannot be reached (never zeros-as-real).
	TrackingQuality *TrackingQuality `json:"tracking_quality"`
}

// TraceSummary is one recent gateway trace from Jaeger.
type TraceSummary struct {
	TraceID    string  `json:"trace_id"`
	Operation  string  `json:"operation"`
	SpanCount  int     `json:"span_count"`
	DurationMs float64 `json:"duration_ms"`
	StartedAt  string  `json:"started_at"`
	JaegerURL  string  `json:"jaeger_url"`
}

// serviceRow describes one cockpit row: the friendly service name + port the HUD
// shows, and the OTel gRPC `rpc_service` label(s) the gateway's otelgrpc client
// instrumentation emits for it (see add-prometheus-infra). The gateway legitimately
// holds this routing knowledge (Rules 1 & 2) — it is the same upstream table as
// internal/upstream, not business logic. Rows with no rpcServices have no
// gateway-client RED series (the edge does not dial them, or is itself the edge),
// so they are sourced as derived/zero and documented as such.
type serviceRow struct {
	name        string
	port        int
	rpcServices []string
}

// cockpitRoster is the fixed set of rows the HUD renders, in display order: every
// RPC service the mux serves is in exactly one row, with the unit's name and port
// from units.yaml.
var cockpitRoster = []serviceRow{
	{name: "gateway", port: 8080, rpcServices: nil}, // the edge itself: aggregate-derived (sum of upstreams)
	{name: "listing", port: 50051, rpcServices: []string{"platform.listing.v1.ListingService"}},
	{name: "search", port: 50052, rpcServices: []string{"platform.search.v1.SearchService"}},
	{name: "identity", port: 50053, rpcServices: []string{
		"platform.identity.v1.AuthService", "platform.identity.v1.AddressService", "platform.identity.v1.SessionService",
		"platform.identity.v1.AccountAdminService", "platform.identity.v1.PrivacyService",
		"platform.identity.v1.StaffService",
	}},
	{name: "engagement", port: 50054, rpcServices: []string{"platform.engagement.v1.EngagementService"}},
	{name: "order", port: 50055, rpcServices: []string{"platform.order.v1.CartService", "platform.order.v1.OrderService"}},
	{name: "payment", port: 50056, rpcServices: []string{"platform.payment.v1.PaymentService"}},
	{name: "chat", port: 50057, rpcServices: []string{"platform.chat.v1.ChatService"}},
	{name: "notification", port: 50058, rpcServices: []string{"platform.notification.v1.NotificationService"}},
	{name: "ai", port: 8000, rpcServices: []string{"platform.ai.v1.AIService", "platform.recommendation.v1.RecommendationService"}},
	{name: "promotion", port: 50061, rpcServices: []string{
		"platform.promotion.v1.VoucherService", "platform.promotion.v1.FlashSaleService",
		"platform.promotion.v1.SubscriptionService", "platform.promotion.v1.SponsoredService",
		"platform.promotion.v1.XuService",
	}},
	{name: "referral", port: 50062, rpcServices: []string{"platform.referral.v1.ReferralService", "platform.sharing.v1.SharingService"}},
	{name: "verification", port: 50064, rpcServices: []string{"platform.verification.v1.VerificationService"}},
	{name: "analytics", port: 50059, rpcServices: []string{"platform.analytics.v1.AnalyticsQueryService"}},
	{name: "audit", port: 50066, rpcServices: []string{"platform.audit.v1.AuditService"}},
	{name: "eval", port: 50067, rpcServices: []string{
		"platform.eval.v1.LabelingService", "platform.eval.v1.EvalAdminService", "platform.eval.v1.FeedbackService",
	}},
	{name: "shop", port: 50068, rpcServices: []string{"platform.shop.v1.ShopService"}},
	{name: "logistics", port: 50069, rpcServices: []string{"platform.logistics.v1.LogisticsService"}},
}

// CockpitConfig carries the cockpit's fixed upstream endpoints. Each empty
// value disables that source (its figures render as unavailable, never random).
type CockpitConfig struct {
	PrometheusURL  string // PROMETHEUS_URL
	JaegerQueryURL string // JAEGER_QUERY_URL (server-side only)
	JaegerUIURL    string // JAEGER_UI_URL (browser-facing base for trace links)
}

const (
	// Fixed cockpit queries: the browser supplies none of these.
	ordersWindow = 24 * time.Hour
	// trackingQualityWindowHours is the fixed window of the cockpit's tracking
	// quality call.
	trackingQualityWindowHours = 24
	recentOrders               = 5
)

// CockpitHandler serves the Admin Cockpit HUD (GET /api/admin/metrics). It
// requires the `insight.view` permission of a user (verified once by the edge), runs a fixed,
// hardcoded PromQL set against Prometheus, asks the analytics service for the order
// figures and Jaeger for recent traces, and shapes the results into
// CockpitMetricsResponse. It never proxies arbitrary queries and never returns
// raw upstream payloads to the browser (Rule 2, thin proxy).
type CockpitHandler struct {
	edge      *Edge
	cfg       CockpitConfig
	analytics analyticsv1.AnalyticsQueryServiceClient // nil → orders unavailable
	http      *http.Client
}

// NewCockpitHandler builds the handler. Empty URLs / a nil analytics client put
// the matching source in degraded mode so the local stack renders without it.
func NewCockpitHandler(e *Edge, cfg CockpitConfig, analytics analyticsv1.AnalyticsQueryServiceClient) *CockpitHandler {
	return &CockpitHandler{
		edge:      e,
		cfg:       cfg,
		analytics: analytics,
		http:      &http.Client{Timeout: 2 * time.Second},
	}
}

// ServeHTTP gates on insight.view, then produces the cockpit response. No
// token → 401, a token without it → 403, both before any upstream call.
func (h *CockpitHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, err := h.edge.resolve(r.Header) //nolint:contextcheck
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeCockpitError(w, http.StatusUnauthorized, "invalid or expired bearer token")
		return
	}
	if p.anonymous() {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeCockpitError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if !readsInsights(p) {
		writeCockpitError(w, http.StatusForbidden, "insufficient_scope: insight.view required")
		return
	}

	ctx := withPrincipal(r.Context(), p)
	resp := h.buildResponse(ctx, r.Header)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(resp)
}

func readsInsights(p resolvedPrincipal) bool {
	return p.ptype == auth.TypeUser && hasScope(p.scopes, staffperm.InsightView)
}

func writeCockpitError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func hasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == want {
			return true
		}
	}
	return false
}

// buildResponse fans the three independent sources out concurrently; each one
// degrades on its own.
func (h *CockpitHandler) buildResponse(ctx context.Context, header http.Header) CockpitMetricsResponse {
	resp := CockpitMetricsResponse{
		Timestamp:    time.Now().Format(time.RFC3339),
		RecentOrders: []RecentOrder{},
		RecentTraces: []TraceSummary{},
	}

	var (
		wg   sync.WaitGroup
		snap promSnapshot
		ok   bool
	)
	wg.Add(4)
	go func() { defer wg.Done(); snap, ok = h.snapshot(ctx) }()
	go func() { defer wg.Done(); h.fillOrders(ctx, header, &resp) }()
	go func() { defer wg.Done(); h.fillTrackingQuality(ctx, header, &resp) }()
	go func() {
		defer wg.Done()
		if traces := h.recentTraces(ctx); traces != nil {
			resp.RecentTraces = traces
		}
	}()
	wg.Wait()
	resp.PrometheusAvailable = ok

	services := make([]ServiceHealth, 0, len(cockpitRoster))
	var totalRPS, sumP95 float64
	var active int
	for _, row := range cockpitRoster {
		sh := ServiceHealth{Name: row.name, Port: row.port, Status: stateUnknown}
		if ok {
			if len(row.rpcServices) == 0 {
				// No gateway-client series for this row (the edge itself, or a
				// service it does not dial): honestly "no data", not idle.
				sh.Status = stateNoData
			} else {
				sh = foldRow(row, snap)
				if sh.RPS > 0 {
					totalRPS += sh.RPS
					if sh.P95Latency != nil {
						sumP95 += *sh.P95Latency
						active++
					}
				}
			}
		}
		services = append(services, sh)
	}

	// the gateway service (the edge itself) has no client series — surface it as the
	// aggregate of everything it routes, so the "Total Gateway Throughput" row is
	// real (derived from real upstream series), not fabricated.
	if ok && len(services) > 0 && services[0].Name == "gateway" {
		services[0].RPS = totalRPS
		if active > 0 {
			avg := sumP95 / float64(active)
			services[0].P95Latency = &avg
		}
		services[0].Status = stateHealthy
	}

	resp.Services = services
	resp.TotalRPS = totalRPS
	if active > 0 {
		avg := sumP95 / float64(active)
		resp.AvgLatencyMs = &avg
	}
	return resp
}
