package edge

import (
	"context"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	tracerName      = "github.com/buidangphuc/agora/edge/gateway"
	liveEventsRoute = "/api/events/live"
)

func startServerSpan(ctx context.Context, name, requestID string) (context.Context, trace.Span) {
	return otel.Tracer(tracerName).Start(ctx, name,
		trace.WithNewRoot(),
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("request_id", requestID)),
	)
}

func endRPCSpan(span trace.Span, err error) {
	if err != nil {
		switch code := connect.CodeOf(err); code {
		case connect.CodeUnknown, connect.CodeInternal, connect.CodeUnavailable, connect.CodeDeadlineExceeded, connect.CodeDataLoss:
			span.SetStatus(otelcodes.Error, code.String())
		}
	}
	span.End()
}

func (e *Edge) traceInterceptor() connect.Interceptor {
	return edgeInterceptor{
		unary: func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (res connect.AnyResponse, err error) {
				ctx, span := startServerSpan(ctx, strings.TrimPrefix(req.Spec().Procedure, "/"), requestIDFrom(ctx))
				defer func() { endRPCSpan(span, err) }()
				return next(ctx, req)
			}
		},
		stream: func(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
			return func(ctx context.Context, conn connect.StreamingHandlerConn) (err error) {
				ctx, span := startServerSpan(ctx, strings.TrimPrefix(conn.Spec().Procedure, "/"), requestIDFrom(ctx))
				defer func() { endRPCSpan(span, err) }()
				return next(ctx, conn)
			}
		},
	}
}

func startRouteSpan(ctx context.Context, route string, rec *statusRecorder) (context.Context, func()) {
	if route == liveEventsRoute {
		return ctx, func() {}
	}
	ctx, span := startServerSpan(ctx, route, requestIDFrom(ctx))
	return ctx, func() {
		if rec.status >= http.StatusInternalServerError {
			span.SetStatus(otelcodes.Error, http.StatusText(rec.status))
		}
		span.End()
	}
}
