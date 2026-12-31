package edge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
)

const (
	// Base name of the gateway's OTel gRPC client duration histogram as rendered
	// by the collector's Prometheus exporter (namespace `marketplace`, OTel
	// `rpc.client.call.duration` unit s → `_seconds`).
	rpcHistogram = "marketplace_rpc_client_call_duration_seconds"
	// Label derived from `rpc_method` ("<service>/<method>") carrying the upstream gRPC service.
	rpcServiceLabel = "rpc_service"
	rpcMethodLabel  = "rpc_method"
	// Label carrying the canonical gRPC status name; "OK" == success.
	rpcStatusLabel = "rpc_response_status_code"

	degradedThresholdErrRate = 0.05 // error-rate at/above which a row is DEGRADED
)

// foldRow collapses a row's (possibly several) rpc_service series into one
// ServiceHealth: RPS summed, error-rate RPS-weighted, p95/p99 the worst-case
// (max) across constituents — quantiles are not additive, so max is the safe
// aggregate. Documented approximation; a per-service server-side metric would
// remove the need to fold.
func foldRow(row serviceRow, snap promSnapshot) ServiceHealth {
	sh := ServiceHealth{Name: row.name, Port: row.port}
	var errWeighted float64
	var seen bool
	for _, svc := range row.rpcServices {
		rps, has := snap.rps[svc]
		if has {
			seen = true
		}
		sh.RPS += rps
		if p, ok := snap.p95[svc]; ok && (sh.P95Latency == nil || p > *sh.P95Latency) {
			sh.P95Latency = &p
		}
		if p, ok := snap.p99[svc]; ok && (sh.P99Latency == nil || p > *sh.P99Latency) {
			sh.P99Latency = &p
		}
		errWeighted += snap.errRate[svc] * rps
	}
	switch {
	case !seen:
		sh.Status = stateNoData // the series has never been scraped for this row
	case sh.RPS > 0:
		// An absent error-rate series with traffic means zero errors (the
		// numerator vector is empty), so 0 is a real value here.
		er := errWeighted / sh.RPS
		sh.ErrorRate = &er
		if er >= degradedThresholdErrRate {
			sh.Status = stateDegraded
		} else {
			sh.Status = stateHealthy
		}
	default:
		sh.Status = stateIdle // reachable but no traffic in the window → error-rate undefined (null)
	}
	return sh
}

// promSnapshot holds one poll of the fixed PromQL set, keyed by rpc_service.
type promSnapshot struct {
	rps     map[string]float64
	p95     map[string]float64
	p99     map[string]float64
	errRate map[string]float64
}

// snapshot runs the fixed query set. Returns ok=false (→ degraded/zeroed shape,
// never random) when PROMETHEUS_URL is unset or Prometheus is unreachable.
func (h *CockpitHandler) snapshot(ctx context.Context) (promSnapshot, bool) {
	if h.cfg.PrometheusURL == "" {
		return promSnapshot{}, false
	}
	rps, err := h.queryVector(ctx, fmt.Sprintf(
		"sum by (%s) (%s)", rpcServiceLabel, byService(fmt.Sprintf("rate(%s_count[1m])", rpcHistogram))))
	if err != nil {
		return promSnapshot{}, false // unreachable → degrade gracefully
	}
	p95, err := h.queryVector(ctx, fmt.Sprintf(
		"1000 * histogram_quantile(0.95, sum by (le, %s) (%s))", rpcServiceLabel, byService(fmt.Sprintf("rate(%s_bucket[5m])", rpcHistogram))))
	if err != nil {
		return promSnapshot{}, false
	}
	p99, err := h.queryVector(ctx, fmt.Sprintf(
		"1000 * histogram_quantile(0.99, sum by (le, %s) (%s))", rpcServiceLabel, byService(fmt.Sprintf("rate(%s_bucket[5m])", rpcHistogram))))
	if err != nil {
		return promSnapshot{}, false
	}
	errRate, err := h.queryVector(ctx, fmt.Sprintf(
		"sum by (%[1]s) (%[2]s) / sum by (%[1]s) (%[3]s)",
		rpcServiceLabel,
		byService(fmt.Sprintf("rate(%s_count{%s!=\"OK\"}[5m])", rpcHistogram, rpcStatusLabel)),
		byService(fmt.Sprintf("rate(%s_count[5m])", rpcHistogram))))
	if err != nil {
		return promSnapshot{}, false
	}
	return promSnapshot{rps: rps, p95: p95, p99: p99, errRate: errRate}, true
}

func byService(expr string) string {
	return fmt.Sprintf(`label_replace(%s, "%s", "$1", "%s", "([^/]+)/.*")`, expr, rpcServiceLabel, rpcMethodLabel)
}

// promQueryResponse is the subset of the Prometheus HTTP API instant-query
// response we consume. The gateway parses it server-side and never forwards it.
type promQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string  `json:"metric"`
			Value  [2]json.RawMessage `json:"value"` // [ <unix_ts>, "<sample>" ]
		} `json:"result"`
	} `json:"data"`
}

// queryVector runs one instant PromQL query and returns rpc_service → sample.
// Samples that are NaN/absent are skipped so idle series read as zero, not junk.
func (h *CockpitHandler) queryVector(ctx context.Context, query string) (map[string]float64, error) {
	endpoint := h.cfg.PrometheusURL + "/api/v1/query?query=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	res, err := h.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("prometheus query %d: %s", res.StatusCode, string(body))
	}

	var pr promQueryResponse
	if err := json.NewDecoder(res.Body).Decode(&pr); err != nil {
		return nil, err
	}
	if pr.Status != "success" {
		return nil, fmt.Errorf("prometheus status %q", pr.Status)
	}

	out := make(map[string]float64, len(pr.Data.Result))
	for _, s := range pr.Data.Result {
		svc := s.Metric[rpcServiceLabel]
		if svc == "" {
			continue
		}
		// value[1] is a JSON string like "12.34"; unquote then parse.
		var raw string
		if err := json.Unmarshal(s.Value[1], &raw); err != nil {
			continue
		}
		v, err := strconv.ParseFloat(raw, 64)
		// ParseFloat accepts "NaN"/"+Inf"; skip non-finite samples (empty
		// histogram_quantile buckets) so idle series read as zero and JSON
		// encoding never fails on a NaN.
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out[svc] = v
	}
	return out, nil
}
