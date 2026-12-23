package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/analytics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/consent"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/erasure"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/identity"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/retention"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/review"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/snapshot"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/writeback"
)

const serviceName = "team-eval"

type built struct {
	pool     *pgxpool.Pool
	health   *healthx.Health
	srv      *grpc.Server
	metrics  lifecycle.Component
	workers  []lifecycle.Component
	closeAll func(context.Context) error
}

func Migrate(ctx context.Context, s config.Settings) error {
	if s.Eval.ROPassword == "" {
		return migrate.Up(ctx, s.Postgres.URL, store.Migrations())
	}
	return migrate.Up(ctx, s.Postgres.URL, store.MigrationsFor(s.Eval.ROPassword))
}

func build(ctx context.Context, s config.Settings) (b *built, err error) {
	logger := logx.New(s.Runtime, serviceName)

	var stack lifecycle.Stack
	defer func() {
		if err != nil {
			_ = stack.Close(context.WithoutCancel(ctx))
		}
	}()

	shutdownOTel, err := otelx.Init(ctx, s.OTel, serviceName)
	if err != nil {
		return nil, fmt.Errorf("otel: %w", err)
	}
	stack.Push(shutdownOTel)

	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return nil, err
	}

	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	stack.Push(func(context.Context) error { pool.Close(); return nil })
	health.Register("postgres", postgres.Checker(pool))

	healthCtx, stopHealth := context.WithCancel(context.WithoutCancel(ctx))
	healthDone := make(chan struct{})
	go func() { _ = health.Run(healthCtx); close(healthDone) }()
	stack.Push(func(context.Context) error { stopHealth(); <-healthDone; return nil })

	m := metrics.New()
	lf := langfuse.New(langfuse.Config{BaseURL: s.Langfuse.BaseURL, PublicKey: s.Langfuse.PublicKey, SecretKey: s.Langfuse.SecretKey})

	consentClient, err := identity.NewConsentClient(s.Upstream.IdentityAddr)
	if err != nil {
		return nil, err
	}
	stack.Push(func(context.Context) error { return consentClient.Close() })

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	evalv1.RegisterLabelingServiceServer(srv, rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool, Langfuse: lf, Metrics: m}))
	th := reliability.Thresholds{
		MinGoldAccuracy: s.Eval.MinGoldAccuracy, MinSelfConsistency: s.Eval.MinSelfConsistency,
		MinKappa: s.Eval.MinKappa, MinControlSamples: s.Eval.MinControlSamples,
	}
	evalv1.RegisterEvalAdminServiceServer(srv, rpc.NewAdminService(rpc.AdminDeps{
		Pool: pool, Langfuse: lf, Metrics: m, Thresholds: th,
	}))
	evalv1.RegisterFeedbackServiceServer(srv, rpc.NewFeedbackService(rpc.FeedbackDeps{Pool: pool, Consent: consentClient, UserHMACKey: s.Eval.UserHMACKey, PendingTTL: s.Eval.PendingFeedbackTTL}))

	erasureConsumer, err := newErasureConsumer(s, pool, lf, m, logger, &stack)
	if err != nil {
		return nil, err
	}

	poller := snapshot.New(snapshot.Config{
		Pool: pool, Langfuse: lf, HMACKey: s.Eval.UserHMACKey,
		Lookback: time.Duration(s.Eval.RealLabelRetentionDays) * 24 * time.Hour,
	})
	reviewer := review.New(review.Config{Pool: pool, Langfuse: lf, SampleRate: s.Eval.ReviewSampleRate, RetentionDays: s.Eval.RealLabelRetentionDays})
	writer := writeback.New(writeback.Config{Pool: pool, Scores: lf, PseudonymKey: s.Eval.PseudonymKey})
	retainer := retention.New(retention.Config{Pool: pool, Scores: lf, RetentionDays: s.Eval.RealLabelRetentionDays})
	sweeper := consent.New(consent.Config{Pool: pool, Consent: consentClient, UserHMACKey: s.Eval.UserHMACKey})
	puller := analytics.New(analytics.Config{Pool: pool, Consent: consentClient, Dir: s.Eval.AnalyticsExportDir})

	m.CounterFunc("eval_snapshot_skipped_total", "Assistant traces skipped by the snapshot poller.",
		prometheus.Labels{"reason": "no_request_id"}, func() float64 { return float64(poller.Stats().SkippedNoRequestID) })
	m.CounterFunc("eval_langfuse_poll_errors_total", "Failed Langfuse poll cycles.", nil,
		func() float64 { return float64(poller.Stats().PollErrors + reviewer.Stats().PollErrors) })
	m.CounterFunc("eval_consent_sweep_errors_total", "Failed consent sweep cycles.", nil,
		func() float64 { return float64(sweeper.Stats().Errors) })
	m.CounterFunc("eval_analytics_pull_errors_total", "Failed analytics export pulls.", nil,
		func() float64 { return float64(puller.Stats().Errors) })
	m.CounterFunc("eval_behaviour_rows_dropped_total", "Analytics rows dropped before labelling.",
		prometheus.Labels{"reason": "no_consent"}, func() float64 { return float64(puller.Stats().DroppedNoConsent) })

	periodic := []struct {
		interval time.Duration
		fn       func(context.Context) error
	}{
		{s.Eval.LangfusePollInterval, poller.PollOnce},
		{s.Eval.LangfusePollInterval, reviewer.PollOnce},
		{s.Eval.LangfusePollInterval, writer.RunOnce},
		{s.Eval.RetentionSweepInterval, retainer.SweepOnce},
		{s.Eval.ConsentSweepInterval, sweeper.SweepOnce},
		{s.Eval.AnalyticsPullInterval, puller.PullOnce},
		{s.Eval.LangfusePollInterval, func(ctx context.Context) error {
			return store.New(pool).RefreshLabelerStats(ctx, s.Eval.PseudonymKey, th)
		}},
		{s.Eval.LangfusePollInterval, func(ctx context.Context) error {
			return store.New(pool).ResolvePendingFeedback(ctx, time.Now())
		}},
	}
	workers := []lifecycle.Component{erasureConsumer}
	for _, p := range periodic {
		w, err := lifecycle.Every(p.interval, p.fn, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
		if err != nil {
			return nil, err
		}
		workers = append(workers, w)
	}

	metricsSrv := lifecycle.HTTP(&http.Server{
		Addr:              net.JoinHostPort(s.Host, strconv.Itoa(s.Metrics.Port)),
		Handler:           metricsMux(m),
		ReadHeaderTimeout: 5 * time.Second,
	}, s.ShutdownGrace/2)

	return &built{pool: pool, health: health, srv: srv, metrics: metricsSrv, workers: workers, closeAll: stack.Close}, nil
}

func newErasureConsumer(s config.Settings, pool *pgxpool.Pool, lf langfuse.API, m *metrics.Metrics, logger *slog.Logger, stack *lifecycle.Stack) (lifecycle.Component, error) {
	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return nil, fmt.Errorf("kafka: %w", err)
	}
	dlq, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, err
	}
	stack.Push(func(context.Context) error { dlq.Close(); return nil })
	client, err := kafkax.NewConsumerClient(s.Kafka, s.Events.ErasureGroup, []string{s.Events.IdentityTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, err
	}
	stack.Push(func(context.Context) error { client.Close(); return nil })
	handler := erasure.New(erasure.Config{Pool: pool, Scores: lf, UserHMACKey: s.Eval.UserHMACKey, Metrics: m})
	return consume.NewConsumer(client, handler.Handle, dlq, consume.Options{
		DLQTopic:       s.Events.IdentityTopic + ".team-eval.dlq",
		RetryBudget:    erasureRetryBudget,
		MaxPollRecords: 1,
		KeyFP:          fp,
		Logger:         logger,
	})
}

const erasureRetryBudget = 25 * time.Second

func metricsMux(m *metrics.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", m.Handler())
	return mux
}

func Run(ctx context.Context, s config.Settings) error {
	b, err := build(ctx, s)
	if err != nil {
		return err
	}
	serveCfg := s.GRPC
	serveCfg.ShutdownGrace = s.ShutdownGrace / 2
	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){b.health.Drain},
		Closers:       []func(context.Context) error{b.closeAll},
		Logger:        logx.New(s.Runtime, serviceName),
	}, lifecycle.StopAfter(grpcx.Serve(b.srv, serveCfg), b.workers...), b.metrics)
}
