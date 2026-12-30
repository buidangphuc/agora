package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.opentelemetry.io/otel"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const jaegerImage = "jaegertracing/all-in-one:1.57@sha256:8f165334f418ca53691ce358c19b4244226ed35c5d18408c5acf305af2065fb9"

func getJSON(ctx context.Context, url, bearer string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode, json.NewDecoder(resp.Body).Decode(out)
}

func TestServedRequestAppearsInRecentTraces(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	testkit.RequireDocker(t)
	jaeger, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: jaegerImage, Env: map[string]string{"COLLECTOR_OTLP_ENABLED": "true"},
			ExposedPorts: []string{"4317/tcp", "16686/tcp"},
			WaitingFor: wait.ForAll(wait.ForListeningPort("4317/tcp"), wait.ForHTTP("/api/services").WithPort("16686/tcp")).
				WithDeadline(90 * time.Second),
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, jaeger)
	if err != nil {
		t.Fatalf("start jaeger: %v", err)
	}
	otlp, err := jaeger.PortEndpoint(ctx, "4317/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	query, err := jaeger.PortEndpoint(ctx, "16686/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}

	tracer, meter := otel.GetTracerProvider(), otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetTracerProvider(tracer); otel.SetMeterProvider(meter) })
	jwks := newJWKSStub(t)
	search, _ := startSearchUpstream(t, false)
	g := startGateway(t, map[string]string{
		"JWKS_URL": jwks.url(), "UPSTREAM_SEARCH_ADDR": search,
		"OTEL_ENABLED": "true", "OTEL_EXPORTER_OTLP_ENDPOINT": otlp, "OTEL_SERVICE_NAME": "",
		"JAEGER_QUERY_URL": query, "JAEGER_UI_URL": "http://jaeger.test",
	})
	waitLive(t, g)
	if err := searchCall(g, ""); err != nil {
		t.Fatalf("SearchListings: %v", err)
	}

	var exported struct {
		Data []struct {
			TraceID string `json:"traceID"`
		} `json:"data"`
	}
	testkit.Eventually(t, 30*time.Second, func() bool {
		code, err := getJSON(ctx, query+"/api/traces?service=gateway&lookback=1h", "", &exported)
		return err == nil && code == http.StatusOK && len(exported.Data) > 0
	})
	claims := &token.Claims{Type: "user", Scopes: []string{"insight.view"}, RegisteredClaims: jwt.RegisteredClaims{
		Subject: "admin-1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}
	unsigned := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	unsigned.Header["kid"] = "kid-1"
	admin, err := unsigned.SignedString(jwks.key)
	if err != nil {
		t.Fatal(err)
	}
	var cockpit edge.CockpitMetricsResponse
	if code, err := getJSON(ctx, g.url()+"/api/admin/metrics", admin, &cockpit); err != nil || code != http.StatusOK {
		t.Fatalf("cockpit = %d, %v, want 200", code, err)
	}
	var found *edge.TraceSummary
	for i, trace := range cockpit.RecentTraces {
		if strings.Contains(trace.Operation, "SearchService/SearchListings") {
			found = &cockpit.RecentTraces[i]
		}
	}
	if found == nil {
		t.Fatalf("recent traces = %+v, want the served SearchListings request", cockpit.RecentTraces)
	}
	if found.JaegerURL != "http://jaeger.test/trace/"+found.TraceID {
		t.Errorf("trace link = %q, want the page of %s", found.JaegerURL, found.TraceID)
	}
	var known struct {
		Data []struct {
			TraceID string `json:"traceID"`
		} `json:"data"`
	}
	if code, err := getJSON(ctx, query+"/api/traces/"+found.TraceID, "", &known); err != nil || code != http.StatusOK ||
		len(known.Data) != 1 || known.Data[0].TraceID != found.TraceID {
		t.Errorf("Jaeger answers %d %+v, %v for trace %s", code, known.Data, err, found.TraceID)
	}
}
