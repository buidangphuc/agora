package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	sdkup "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/config"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/staff"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/token"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/upstream"
)

const (
	serviceName  = "identity"
	auditScope   = "audit.write"
	orderScope   = "order.internal.read"
	paymentScope = "payment.internal.read"
	closeGrace   = 2 * time.Second
	jwksGrace    = 5 * time.Second
	seedTimeout  = 30 * time.Second
	purgeMessage = "outbox purge"
)

type built struct {
	pool      *pgxpool.Pool
	health    *healthx.Health
	relayer   *outbox.Relayer
	purgeTick func(context.Context) error
	run       func(context.Context) error
	closeAll  func(context.Context) error
}

func Run(ctx context.Context, s config.Settings) error {
	b, err := build(ctx, s, nil)
	if err != nil {
		return err
	}
	return b.run(ctx)
}

func build(ctx context.Context, s config.Settings, pub outbox.Publisher) (b *built, err error) {
	logger := redactHandoffPrincipal(logx.New(s.Runtime, serviceName))

	signer, err := token.NewSigner(s.JWT.PrivateKey, s.JWT.KID)
	if err != nil {
		return nil, fmt.Errorf("build token signer: %w", err)
	}
	if err := s.RequireNonDevSigningKey(signer.KID(), signer.PublicKey()); err != nil {
		return nil, err
	}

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

	if pub == nil {
		producer, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
		if err != nil {
			return nil, fmt.Errorf("kafka: %w", err)
		}
		stack.Push(func(context.Context) error { producer.Close(); return nil })
		pub = producer
	}

	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return nil, fmt.Errorf("log key fingerprint: %w", err)
	}

	outStore, err := store.Outbox(pool)
	if err != nil {
		return nil, err
	}

	auditConn, err := auditx.Dial(sdkconfig.Audit{Addr: s.Upstream.AuditAddr}, "service-"+serviceName, auditScope)
	if err != nil {
		return nil, fmt.Errorf("audit: %w", err)
	}
	if auditConn == nil {
		return nil, errors.New("audit: UPSTREAM_AUDIT_ADDR is required")
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	gate := auditx.NewGate(upstream.NewAuditWriter(auditConn), logger)

	orderConn, err := sdkup.NewClient(s.Upstream.OrderAddr, sdkup.AsService("service-"+serviceName, orderScope))
	if err != nil {
		return nil, fmt.Errorf("order upstream: %w", err)
	}
	stack.Push(func(context.Context) error { return orderConn.Close() })
	paymentConn, err := sdkup.NewClient(s.Upstream.PaymentAddr, sdkup.AsService("service-"+serviceName, paymentScope))
	if err != nil {
		return nil, fmt.Errorf("payment upstream: %w", err)
	}
	stack.Push(func(context.Context) error { return paymentConn.Close() })

	ttl := time.Duration(s.JWT.TTLSeconds) * time.Second
	users := store.NewPostgresUserRepository(pool)
	obligations := upstream.NewObligations(orderConn, paymentConn)
	deletion := identity.NewAccountDeletionService(identity.AccountDeletionDeps{
		Users:       deletionRepo{PostgresUserRepository: users, pool: pool},
		Obligations: obligations,
		Window:      s.AccountDeletion.CancelWindow,
		SessionTTL:  ttl,
		Gate:        gate,
	})
	sessions := store.NewPostgresSessionRepository(pool)
	svc, err := identity.NewAuthService(users, sessions, signer, ttl, []byte(s.RefreshToken.HMACSecret), gate)
	if err != nil {
		return nil, err
	}
	svc.WithHandoff(store.NewPostgresHandoffRepository(pool)).WithSellerTerms(s.SellerTerms.Versions).WithLegalVersions(s.LegalTerms.Versions, s.PrivacyPolicy.Versions).WithAccountMail(users)
	if s.Handoff.TTLOverride > 0 {
		svc.WithHandoffTTL(s.Handoff.TTLOverride)
	}

	if s.SeedAdmin.Enabled {
		sctx, cancel := context.WithTimeout(ctx, seedTimeout)
		if err := svc.EnsureAdmin(sctx, s.SeedAdmin.Email, s.SeedAdmin.Password); err != nil {
			logger.WarnContext(ctx, "seed admin failed", "err", err)
		}
		cancel()
	}

	resets := identity.NewPasswordResets(users, logger)
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, rpc.Handlers{
		Auth:    rpc.NewAuthHandler(svc).WithLogger(logger).WithPasswordResets(resets),
		Address: rpc.NewAddressHandler(store.NewPostgresAddressRepository(pool), logger),
		Session: rpc.NewSessionHandler(sessions, logger).WithTokenTTL(ttl),
		Profile: rpc.NewProfileHandler(users, logger),
		Admin:   rpc.NewAccountAdminHandler(svc, users, logger),
		Staff:   rpc.NewStaffHandler(staff.NewService(users, gate, svc), logger),
		Privacy: rpc.NewPrivacyHandler(users, s.LegalTerms, s.PrivacyPolicy, s.SellerTerms, logger).WithAccountDeletion(deletion).WithExport(store.NewPostgresExportRepository(pool)),
		Consent: rpc.NewConsentLookupHandler(users, logger),
		Mail:    rpc.NewAccountMailHandler(svc, logger),
	})

	relayer, err := outbox.NewRelayer(outStore, pub, outbox.RelayerOptions{
		Topic:  s.Events.IdentityTopic,
		Config: s.Outbox,
		Logger: slog.New(events.RedactingHandler(logger.Handler(), fp)),
	})
	if err != nil {
		return nil, err
	}

	purgeTick := func(ctx context.Context) error {
		n, err := outStore.Purge(ctx, s.OutboxPurge.Retention)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			logger.WarnContext(ctx, purgeMessage+" failed; will retry")
		case n > 0:
			logger.InfoContext(ctx, purgeMessage+" done", "rows_purged", n)
		}
		return nil
	}
	purge, err := lifecycle.Every(s.OutboxPurge.Interval, purgeTick, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return nil, err
	}

	sweeper := identity.NewSessionSweeper(sessions, identity.SessionSweeperConfig{
		SessionRetention:      s.Retention.Session,
		LoginHistoryRetention: s.Retention.LoginHistory,
		Interval:              s.Retention.SweepInterval,
		BatchSize:             s.Retention.SweepBatchSize,
	}, logger).WithMailPurger(users).WithThrottlePurger(users).WithSuspensionLifter(svc)
	sweep, err := lifecycle.Every(s.Retention.SweepInterval, sweeper.Tick, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return nil, err
	}

	eraseEvery := s.AccountDeletion.SweepInterval
	if eraseEvery <= 0 {
		eraseEvery = s.Retention.SweepInterval
	}
	erasure := identity.NewErasureSweeper(users, obligations, identity.ErasureSweeperConfig{
		Interval:   eraseEvery,
		BatchSize:  s.Retention.SweepBatchSize,
		SessionTTL: ttl,
	}, logger)
	erase, err := lifecycle.Every(eraseEvery, erasure.Tick, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return nil, err
	}

	jwks := lifecycle.HTTP(&http.Server{
		Addr:              net.JoinHostPort(s.Host, strconv.Itoa(s.JWT.JWKSHTTPPort)),
		Handler:           token.JWKSHandler(token.PublicKey{Kid: signer.KID(), Key: signer.PublicKey()}),
		ReadHeaderTimeout: 5 * time.Second,
	}, jwksGrace)

	return &built{
		pool:      pool,
		health:    health,
		relayer:   relayer,
		purgeTick: purgeTick,
		closeAll:  stack.Close,
		run: func(ctx context.Context) error {
			return lifecycle.Run(ctx, lifecycle.Options{
				ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
				CloseGrace:    closeGrace,
				DrainDelay:    s.DrainDelay,
				OnShutdown:    []func(){health.Drain},
				Closers:       []func(context.Context) error{stack.Close},
				Logger:        logger,
			}, health, jwks, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, resets, purge, sweep, erase))
		},
	}, nil
}

type deletionRepo struct {
	*store.PostgresUserRepository
	pool *pgxpool.Pool
}

func (r deletionRepo) DeletionEraseAfter(ctx context.Context, userID string) (time.Time, error) {
	var erase *time.Time
	err := r.pool.QueryRow(ctx, `SELECT erase_after FROM users WHERE id = $1 AND `+store.LiveUserSQL+``, userID).Scan(&erase)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && erase == nil) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("read erase_after: %w", err)
	}
	return *erase, nil
}
