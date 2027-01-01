package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/alerts"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/config"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/inbox"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/names"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/prefs"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/rpc"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const (
	serviceName = "notification"
	closeGrace  = 2 * time.Second

	referralTopic    = "referral.events"
	referralDLQTopic = "referral.events.notification.dlq"
	referralGroup    = "notification.referral"

	mockMailRetention = 24 * time.Hour
	mockMailPurge     = time.Hour
	erasedSenderPurge = time.Hour
)

type inboxStore struct{ *store.Notifications }

func (s inboxStore) MarkAsRead(ctx context.Context, id, userID string, audience notificationv1.NotificationAudience) error {
	err := s.Notifications.MarkAsRead(ctx, id, userID, audience)
	if errors.Is(err, store.ErrNotFound) {
		return inbox.ErrNotFound
	}
	return err
}

func consumer(s config.Settings, logger *slog.Logger, fp *kafkax.Fingerprinter, dlq consume.DLQProducer, stack *lifecycle.Stack, topic, dlqTopic, group string, h consume.Handler) (lifecycle.Component, error) {
	client, err := kafkax.NewConsumerClient(s.Kafka, group, []string{topic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(client))
	c, err := events.NewConsumer(client, h, dlq, dlqTopic, fp, logger)
	if err != nil {
		return nil, fmt.Errorf("consumer %s: %w", group, err)
	}
	return c, nil
}

func Run(ctx context.Context, s config.Settings) (err error) {
	logger := logx.New(s.Runtime, serviceName)

	var stack lifecycle.Stack
	defer func() {
		if err != nil {
			_ = stack.Close(context.WithoutCancel(ctx))
		}
	}()

	mocks, err := mockdata.New(s.MockData, mail.MockAdapter)
	if err != nil {
		return err
	}
	mocks.LogActive(logger)

	shutdownOTel, err := otelx.Init(ctx, s.OTel, serviceName)
	if err != nil {
		return fmt.Errorf("otel: %w", err)
	}
	stack.Push(shutdownOTel)

	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return err
	}

	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	stack.Push(func(context.Context) error { pool.Close(); return nil })
	health.Register("postgres", postgres.Checker(pool))

	n := s.Notification
	resolver, err := names.New(n.ShopAddr, n.IdentityAddr, logger)
	if err != nil {
		return fmt.Errorf("names: %w", err)
	}
	stack.Push(func(context.Context) error { resolver.Close(); return nil })
	issuer, err := mail.NewIssuer(n.IdentityAddr)
	if err != nil {
		return fmt.Errorf("account mail: %w", err)
	}
	stack.Push(func(context.Context) error { return issuer.Close() })

	h, err := rpc.NewHandler(inboxStore{store.NewNotifications(pool)},
		alerts.NewService(store.NewAlerts(pool)), prefs.NewService(store.NewPrefs(pool)), logger)
	if err != nil {
		return err
	}
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, h)

	var fp *kafkax.Fingerprinter
	if s.LogKeyFP.Secret != "" {
		if fp, err = kafkax.NewFingerprinter(s.LogKeyFP.Secret); err != nil {
			return fmt.Errorf("log key fingerprint: %w", err)
		}
	}
	dlq, err := kafkax.NewProducer(s.Kafka)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(context.Context) error { dlq.Close(); return nil })

	identityTopic, erasureGroup := n.IdentityTopic, n.ErasureConsumerGroup
	if identityTopic == "" {
		identityTopic = "identity.events"
	}
	if erasureGroup == "" {
		erasureGroup = "notification.erasure"
	}
	mockMails := store.NewMockMails(pool)
	purge, err := lifecycle.Every(mockMailPurge, func(ctx context.Context) error {
		_, err := mockMails.Purge(ctx, time.Now().Add(-mockMailRetention))
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}
	senderPurge, err := lifecycle.Every(erasedSenderPurge, func(ctx context.Context) error {
		_, err := store.PurgeErasedSenders(ctx, pool, time.Now().Add(-store.ErasedSenderRetention))
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}
	specs := []struct {
		topic, dlq, group string
		handler           consume.Handler
	}{
		{n.ListingTopic, n.ListingDLQTopic, n.ListingConsumerGroup, events.NewListingHandler(pool, n.LowStockThreshold, logger)},
		{n.ChatTopic, n.ChatDLQTopic, n.ChatConsumerGroup, events.NewChatHandler(pool, resolver, logger)},
		{n.OrderTopic, n.OrderDLQTopic, n.OrderConsumerGroup, events.NewOrderHandler(pool, logger)},
		{n.ParcelTopic, n.ParcelDLQTopic, n.ParcelConsumerGroup, events.NewParcelHandler(pool, logger)},
		{n.PaymentTopic, n.PaymentDLQTopic, n.PaymentConsumerGroup, events.NewPaymentHandler(pool, logger)},
		{referralTopic, referralDLQTopic, referralGroup, events.NewReferralHandler(pool, logger)},
		{identityTopic, identityTopic + ".notification.dlq", erasureGroup, events.IdentityEventHandler(store.NewEraser(pool), fp, logger)},
		{identityTopic, identityTopic + ".notification-mail.dlq", n.MailConsumerGroup, events.NewAccountMailHandler(issuer, mail.SelectSender(mocks, mockMails), n.BuyerAppURL, logger)},
	}
	components := []lifecycle.Component{health, grpcx.Serve(srv, s.GRPC), purge, senderPurge}
	for _, sp := range specs {
		c, err := consumer(s, logger, fp, dlq, &stack, sp.topic, sp.dlq, sp.group, sp.handler)
		if err != nil {
			return err
		}
		components = append(components, c)
	}

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, components...)
}
