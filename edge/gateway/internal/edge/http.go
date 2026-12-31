package edge

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// attemptCounter counts upstream attempts made while serving one request, so the
// edge.request log line can report them (a retried read shows attempts > 1).
type attemptCounter struct{ n atomic.Int32 }

type attemptsKeyType struct{}

func withAttempts(ctx context.Context, c *attemptCounter) context.Context {
	return context.WithValue(ctx, attemptsKeyType{}, c)
}

func (c *attemptCounter) add() {
	if c != nil {
		c.n.Add(1)
	}
}

func (c *attemptCounter) value() int {
	if c == nil {
		return 0
	}
	return int(c.n.Load())
}

func noteAttempt(ctx context.Context) {
	c, _ := ctx.Value(attemptsKeyType{}).(*attemptCounter)
	c.add()
}

// statusRecorder captures the status code a plain-HTTP handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

const codeOK = "ok"

// httpCode maps an HTTP status to the Connect code name the unary log uses.
func httpCode(status int) string {
	switch {
	case status >= 200 && status < 300:
		return codeOK
	case status == http.StatusUnauthorized:
		return connect.CodeUnauthenticated.String()
	case status == http.StatusForbidden:
		return connect.CodePermissionDenied.String()
	case status == http.StatusTooManyRequests:
		return connect.CodeResourceExhausted.String()
	case status == http.StatusBadRequest:
		return connect.CodeInvalidArgument.String()
	case status >= 500:
		return connect.CodeInternal.String()
	default:
		return "http_" + strconv.Itoa(status)
	}
}

// edgeHTTP gives a plain http.Handler the edge policy Connect handlers get from
// the interceptor chain: request id (validated or minted, echoed on the
// response), a per-caller rate limit and one edge.request log line. The wrapped
// handler keeps resolving the principal itself. A nil limiter skips the limit.
func (e *Edge) edgeHTTP(next http.Handler, route string, lim *rateLimiter, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rid := sanitizeRequestID(strings.TrimSpace(r.Header.Get("X-Request-Id")))
		w.Header().Set("X-Request-Id", rid)
		attempts := &attemptCounter{}
		rec := &statusRecorder{ResponseWriter: w}
		ctx, endSpan := startRouteSpan(withAttempts(withRequestID(r.Context(), rid), attempts), route, rec)
		defer endSpan()
		r = r.WithContext(ctx)

		// Identify the caller for the bucket key and the log line. A verified
		// user is keyed by id; everyone else (including an invalid token, which
		// the handler answers itself) by client IP.
		principal, key := resolvedPrincipal{id: anonymousID, ptype: auth.TypeAnonymous}, "ip:"+e.httpClientIP(r)
		if p := e.beaconPrincipal(r); p.GetId() != anonymousID { //nolint:contextcheck
			principal, key = resolvedPrincipal{id: p.GetId(), ptype: auth.PrincipalType(enumtext.Of(p.GetType()))}, "user:"+p.GetId()
		}

		if lim != nil && !lim.allow(key) {
			rec.Header().Set("Retry-After", "1")
			http.Error(rec, "rate limit exceeded", http.StatusTooManyRequests)
		} else {
			next.ServeHTTP(rec, r)
		}
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		attrs := []any{"method", route}
		attrs = append(attrs, e.principalLogAttrs(principal)...)
		attrs = append(attrs,
			"code", httpCode(rec.status),
			"status", rec.status,
			"latency_ms", time.Since(start).Milliseconds(),
			"request_id", rid,
			"attempts", attempts.value(),
		)
		logger.InfoContext(r.Context(), "edge.request", attrs...) //nolint:contextcheck
	})
}

func (e *Edge) httpClientIP(r *http.Request) string {
	if ip := e.clientInfoFor(r.RemoteAddr, r.Header).ip; ip != "" {
		return ip
	}
	return clientIP(r.RemoteAddr)
}
