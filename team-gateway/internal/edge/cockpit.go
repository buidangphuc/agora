package edge

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	analyticsv1 "github.com/buidangphuc/team-gateway/generated/platform/analytics/v1"
)

// ServiceHealth is one cockpit row. RPS is a plain number (an absent rate series
// genuinely means no calls). The latency and error-rate fields are pointers: nil
// serialises to JSON null and means "no sample in the window / source
// unavailable" — never a fabricated 0. Status is one of HEALTHY, DEGRADED, IDLE
// (reachable, no traffic), NO_DATA (no gateway-side series for this row) or
// UNKNOWN (Prometheus unreachable).
type ServiceHealth struct {
	Name       string   `json:"name"`
	Port       int      `json:"port"`
	Status     string   `json:"status"`
	RPS        float64  `json:"rps"`
	P95Latency *float64 `json:"p95_latency_ms"`
	P99Latency *float64 `json:"p99_latency_ms"`
	ErrorRate  *float64 `json:"error_rate"`
}

// CockpitMetricsResponse is the shaped cockpit payload. PrometheusAvailable is
// false when PROMETHEUS_URL is unset/unreachable — consumers must then render an
// unavailable state rather than the (meaningless) zero RPS. TotalOrders24h and
// TotalRevenue24h come from team-analytics' order_facts and are null when it is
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
	// TrackingQuality is team-analytics' 24h tracking data-quality report, null
	// when team-analytics cannot be reached (never zeros-as-real).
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

// cockpitRoster is the fixed set of rows the HUD renders, in display order. The
// same 10 services as before; the rpc_service mappings mirror internal/upstream.
var cockpitRoster = []serviceRow{
	{name: "team-gateway", port: 8080, rpcServices: nil}, // the edge itself: aggregate-derived (sum of upstreams)
	{name: "team-domain", port: 50051, rpcServices: []string{"platform.listing.v1.ListingService"}},
	{name: "team-search", port: 50052, rpcServices: []string{"platform.search.v1.SearchService"}},
	{name: "team-identity", port: 50053, rpcServices: []string{"platform.identity.v1.AuthService", "platform.identity.v1.AddressService"}},
	{name: "team-engagement", port: 50054, rpcServices: []string{"platform.engagement.v1.EngagementService"}},
	{name: "team-order", port: 50055, rpcServices: []string{"platform.order.v1.CartService", "platform.order.v1.OrderService"}},
	{name: "team-payment", port: 50056, rpcServices: []string{"platform.payment.v1.PaymentService"}},
	{name: "team-chat", port: 50057, rpcServices: []string{"platform.chat.v1.ChatService"}},
	{name: "team-notification", port: 50058, rpcServices: []string{"platform.notification.v1.NotificationService"}},
	{name: "team-ai", port: 8000, rpcServices: []string{"platform.ai.v1.AIService"}},
}

// CockpitConfig carries the cockpit's fixed upstream endpoints. Each empty
// value disables that source (its figures render as unavailable, never random).
type CockpitConfig struct {
	PrometheusURL  string // PROMETHEUS_URL
	JaegerQueryURL string // JAEGER_QUERY_URL (server-side only)
	JaegerUIURL    string // JAEGER_UI_URL (browser-facing base for trace links)
}

const (
	// adminScope is the scope identity grants the admin role; the cockpit needs it.
	adminScope = "admin"
	// Fixed cockpit queries: the browser supplies none of these.
	ordersWindow = 24 * time.Hour
	// trackingQualityWindowHours is the fixed window of the cockpit's tracking
	// quality call.
	trackingQualityWindowHours = 24
	recentOrders               = 5
)

// CockpitHandler serves the Admin Cockpit HUD (GET /api/admin/metrics). It
// requires the `admin` scope (verified once by the edge), runs a fixed,
// hardcoded PromQL set against Prometheus, asks team-analytics for the order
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

// ServeHTTP gates on the admin scope, then produces the cockpit response. No
// token → 401, a token without `admin` → 403, both before any upstream call.
func (h *CockpitHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, err := h.edge.resolve(r.Header) //nolint:contextcheck
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeCockpitError(w, http.StatusUnauthorized, "invalid or expired bearer token")
		return
	}
	if p.ptype == "anonymous" {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeCockpitError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if !hasScope(p.scopes, adminScope) {
		writeCockpitError(w, http.StatusForbidden, "insufficient_scope: admin required")
		return
	}

	ctx := withPrincipal(r.Context(), p)
	resp := h.buildResponse(ctx, r.Header)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(resp)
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
		sh := ServiceHealth{Name: row.name, Port: row.port, Status: "UNKNOWN"}
		if ok {
			if len(row.rpcServices) == 0 {
				// No gateway-client series for this row (the edge itself, or a
				// service it does not dial): honestly "no data", not idle.
				sh.Status = "NO_DATA"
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

	// team-gateway (the edge itself) has no client series — surface it as the
	// aggregate of everything it routes, so the "Total Gateway Throughput" row is
	// real (derived from real upstream series), not fabricated.
	if ok && len(services) > 0 && services[0].Name == "team-gateway" {
		services[0].RPS = totalRPS
		if active > 0 {
			avg := sumP95 / float64(active)
			services[0].P95Latency = &avg
		}
		services[0].Status = "HEALTHY"
	}

	resp.Services = services
	resp.TotalRPS = totalRPS
	if active > 0 {
		avg := sumP95 / float64(active)
		resp.AvgLatencyMs = &avg
	}
	return resp
}
