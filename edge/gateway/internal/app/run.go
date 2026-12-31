package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/rs/cors"

	"github.com/buidangphuc/agora/edge/gateway/internal/chatfeed"
	"github.com/buidangphuc/agora/edge/gateway/internal/config"
	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/events"
	"github.com/buidangphuc/agora/edge/gateway/internal/revocation"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
)

const (
	service       = "gateway"
	primeInterval = 5 * time.Second
	primeTimeout  = 5 * time.Second
)

func Run(ctx context.Context, s config.Settings) error {
	logger := slog.New(edge.NewPrincipalScrubHandler(logx.New(s.Runtime, service).Handler()))
	slog.SetDefault(logger)

	var stack lifecycle.Stack
	fail := func(err error) error { return errors.Join(err, stack.Close(ctx)) }

	shutdownOTel, err := otelx.Init(ctx, s.OTel, service)
	if err != nil {
		return fmt.Errorf("init telemetry: %w", err)
	}
	stack.Push(shutdownOTel)

	mocks, err := mockdata.New(s.Mock)
	if err != nil {
		return fail(fmt.Errorf("mock data: %w", err))
	}
	mocks.LogActive(logger)

	fingerprinter, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fail(fmt.Errorf("log key fingerprinter: %w", err))
	}

	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return fail(fmt.Errorf("init health: %w", err))
	}

	verifier := token.NewVerifier(s.Auth.JWKSURL, time.Duration(s.Auth.JWKSCacheTTLSeconds)*time.Second)
	health.Register("jwks", verifier.Check)

	producer, err := kafkax.NewProducer(s.Kafka)
	if err != nil {
		return fail(fmt.Errorf("kafka producer: %w", err))
	}
	stack.Push(func(context.Context) error { producer.Close(); return nil })
	analytics := events.NewKafkaPublisher(producer, s.Events.AnalyticsTopic)

	clients, err := upstream.Dial(
		time.Duration(s.Upstream.DialTimeout*float64(time.Second)),
		upstreamAddrs(s.Upstream),
	)
	if err != nil {
		return fail(fmt.Errorf("dial upstreams: %w", err))
	}
	stack.Push(func(context.Context) error { clients.Close(); return nil })

	e := edge.NewEdge(
		verifier,
		s.PublicScopesList(),
		time.Duration(s.Edge.CallTimeoutSecs*float64(time.Second)),
		s.Edge.RetryMax,
		s.Edge.RateLimitRPS,
		s.Edge.RateLimitBurst,
	).
		WithTrackLimit(s.Edge.TrackRateLimitRPS, s.Edge.TrackRateLimitBurst).
		WithCallbackLimit(s.Edge.CallbackRateLimitRPS, s.Edge.CallbackRateLimitBurst).
		WithTrackPublishTimeout(s.Events.TrackPublishTimeout).
		WithAICallTimeout(time.Duration(s.Edge.AICallTimeoutSecs * float64(time.Second))).
		WithStreamMaxBytes(s.Edge.StreamMaxRequestBytes).
		WithStreamRevocationCheck(time.Duration(s.Edge.StreamRevocationCheckSecs * float64(time.Second))).
		WithReflection(s.ReflectionEnabled).
		WithFingerprinter(fingerprinter)

	trusted, err := edge.ParseTrustedProxies(s.Edge.TrustedProxies, nil)
	if err != nil {
		return fail(err)
	}
	e.WithTrustedProxies(trusted)
	if s.Edge.TrustedProxies == "" {
		logger.InfoContext(ctx, "TRUSTED_PROXIES empty: X-Forwarded-For is ignored; client IP is the socket peer")
	}

	list := revocation.NewDenylist()
	consumer, err := revocation.NewConsumer(s.Kafka, s.Identity.Topic, list, logger)
	if err != nil {
		return fail(err)
	}
	e.WithRevocations(list)
	if err := revocation.RegisterMetrics(consumer); err != nil {
		logger.WarnContext(ctx, "revocation metrics not registered", "err", err)
	}
	health.Register("revocation", func(context.Context) error {
		if !consumer.CaughtUp() {
			return errors.New("revocation: denylist has not caught up")
		}
		return nil
	})

	feed, err := chatfeed.New(s.Kafka, s.Chat.Topic, edge.GlobalBroker, logger)
	if err != nil {
		return fail(err)
	}
	if err := chatfeed.RegisterMetrics(feed); err != nil {
		logger.WarnContext(ctx, "chat feed metrics not registered", "err", err)
	}

	corsMW := cors.New(cors.Options{
		AllowedOrigins:   s.CORSOriginsList(),
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		AllowedHeaders:   []string{"Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms", "Authorization", "X-Request-Id", "Idempotency-Key"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: true,
	})
	edgeMux := edge.NewMux(clients, e, analytics, edge.CockpitConfig{
		PrometheusURL:  s.Edge.PrometheusURL,
		JaegerQueryURL: s.Edge.JaegerQueryURL,
		JaegerUIURL:    s.Edge.JaegerUIURL,
	}, logger)

	mux := http.NewServeMux()
	mux.Handle(healthHandler(health.Server()))
	mux.Handle("/", corsMW.Handler(edgeMux))

	srv := newHTTPServer(s.Addr(), mux)

	opts := lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}
	logger.InfoContext(ctx, "gateway listening (Connect: gRPC + gRPC-web + JSON)", "addr", srv.Addr)
	return lifecycle.Run(ctx, opts,
		lifecycle.HTTP(srv, s.ShutdownGrace*4/5),
		lifecycle.Func(func(ctx context.Context) error { trusted.Run(ctx, 30*time.Second); <-ctx.Done(); return nil }),
		lifecycle.Func(consumer.Run),
		lifecycle.Func(feed.Run),
		lifecycle.Func(health.Run),
		lifecycle.Func(func(ctx context.Context) error { return primeJWKS(ctx, verifier, logger) }),
	)
}

const serverIdleTimeout = 120 * time.Second

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: serverIdleTimeout, Protocols: new(http.Protocols)}
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	return srv
}

func primeJWKS(ctx context.Context, v *token.Verifier, logger *slog.Logger) error {
	t := time.NewTicker(primeInterval)
	defer t.Stop()
	for {
		pctx, cancel := context.WithTimeout(ctx, primeTimeout)
		err := v.Prime(pctx)
		cancel()
		if err == nil {
			<-ctx.Done()
			return nil
		}
		logger.WarnContext(ctx, "JWKS prime failed (retrying in background)", "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

func upstreamAddrs(u config.Upstream) []upstream.Addr {
	return []upstream.Addr{
		{Name: "search", Address: u.SearchAddr},
		{Name: "listing", Address: u.ListingAddr},
		{Name: "identity", Address: u.IdentityAddr},
		{Name: "engagement", Address: u.EngagementAddr},
		{Name: "order", Address: u.OrderAddr},
		{Name: "payment", Address: u.PaymentAddr},
		{Name: "chat", Address: u.ChatAddr},
		{Name: "ai", Address: u.AIAddr},
		{Name: "recommendation", Address: u.RecAddr},
		{Name: "promotion", Address: u.PromotionAddr},
		{Name: "notification", Address: u.NotificationAddr},
		{Name: "analytics", Address: u.AnalyticsAddr},
		{Name: "referral", Address: u.ReferralAddr},
		{Name: "verification", Address: u.VerificationAddr},
		{Name: "audit", Address: u.AuditAddr},
		{Name: "eval", Address: u.EvalAddr},
		{Name: "shop", Address: u.ShopAddr},
		{Name: "logistics", Address: u.LogisticsAddr},
	}
}
