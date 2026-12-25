package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

const maxHoldDays = 3650

type Upstream struct {
	OrderAddr string `env:"UPSTREAM_ORDER_ADDR"`
	AuditAddr string `env:"UPSTREAM_AUDIT_ADDR"`

	VerificationAddr string `env:"UPSTREAM_VERIFICATION_ADDR"`
}

func (u Upstream) ResolveFor(sdkconfig.Runtime) error {
	var errs []error
	if strings.TrimSpace(u.OrderAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_ORDER_ADDR is required"))
	}
	if strings.TrimSpace(u.AuditAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_AUDIT_ADDR is required"))
	}
	if strings.TrimSpace(u.VerificationAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_VERIFICATION_ADDR is required"))
	}
	return errors.Join(errs...)
}

type Events struct {
	PaymentTopic  string `env:"PAYMENT_EVENTS_TOPIC" default:"payment.events"`
	OrderTopic    string `env:"ORDER_EVENTS_TOPIC" default:"order.events"`
	ConsumerGroup string `env:"PAYMENT_SETTLEMENT_CONSUMER_GROUP" default:"payment.settlement"`
	DLQTopic      string `env:"PAYMENT_SETTLEMENT_DLQ_TOPIC" default:"order.events.payment-settlement.dlq"`
	ErasureGroup  string `env:"PAYMENT_ERASURE_CONSUMER_GROUP" default:"payment.erasure"`
	ErasureDLQ    string `env:"PAYMENT_ERASURE_DLQ_TOPIC" default:"identity.events.payment.dlq"`
}

type Payout struct {
	HoldDays   int    `env:"PAYOUT_HOLD_DAYS" default:"7"`
	HoldWindow string `env:"PAYOUT_HOLD_WINDOW"`
	Window     time.Duration
}

func (p *Payout) ResolveFor(sdkconfig.Runtime) error {
	if p.HoldDays < 0 || p.HoldDays > maxHoldDays {
		return fmt.Errorf("PAYOUT_HOLD_DAYS must be between 0 and %d, got %d", maxHoldDays, p.HoldDays)
	}
	raw := strings.TrimSpace(p.HoldWindow)
	if raw == "" {
		p.Window = time.Duration(p.HoldDays) * 24 * time.Hour
		return nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("PAYOUT_HOLD_WINDOW is not a Go duration (e.g. 168h, 20s): %q", p.HoldWindow)
	}
	if d < 0 || d > maxHoldDays*24*time.Hour {
		return fmt.Errorf("PAYOUT_HOLD_WINDOW must be between 0 and %d days, got %s", maxHoldDays, d)
	}
	p.Window = d
	return nil
}

type XuReview struct {
	Percent int   `env:"PAYOUT_XU_REVIEW_PERCENT" default:"30"`
	Min     int64 `env:"PAYOUT_XU_REVIEW_MIN" default:"1000000"`
}

func (x XuReview) ResolveFor(sdkconfig.Runtime) error {
	if x.Percent < 1 || x.Percent > 100 {
		return fmt.Errorf("PAYOUT_XU_REVIEW_PERCENT must be between 1 and 100, got %d", x.Percent)
	}
	if x.Min < 0 {
		return fmt.Errorf("PAYOUT_XU_REVIEW_MIN must not be negative, got %d", x.Min)
	}
	return nil
}

const maxCommissionRateBps = 3000

type Commission struct {
	RateBps int64 `env:"COMMISSION_RATE_BPS" default:"500"`
}

func (c Commission) ResolveFor(sdkconfig.Runtime) error {
	if c.RateBps < 0 || c.RateBps > maxCommissionRateBps {
		return fmt.Errorf("COMMISSION_RATE_BPS must be between 0 and %d, got %d", maxCommissionRateBps, c.RateBps)
	}
	return nil
}

type Provider struct {
	MockSecret    string        `env:"MOCK_PROVIDER_SECRET"`
	SweepInterval time.Duration `env:"PAYMENT_SWEEP_INTERVAL" default:"1m"`
	CheckAfter    time.Duration `env:"PAYMENT_CHECK_AFTER" default:"5m"`
	RefundMaxWait time.Duration `env:"PAYMENT_REFUND_MAX_WAIT" default:"6h"`
}

func (p Provider) ResolveFor(sdkconfig.Runtime) error {
	if p.SweepInterval <= 0 {
		return fmt.Errorf("PAYMENT_SWEEP_INTERVAL must be positive, got %s", p.SweepInterval)
	}
	if p.CheckAfter <= 0 {
		return fmt.Errorf("PAYMENT_CHECK_AFTER must be positive, got %s", p.CheckAfter)
	}
	if p.RefundMaxWait < p.SweepInterval {
		return fmt.Errorf("PAYMENT_REFUND_MAX_WAIT must be at least PAYMENT_SWEEP_INTERVAL, got %s", p.RefundMaxWait)
	}
	return nil
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres   sdkconfig.Postgres
	OTel       sdkconfig.OTel
	Kafka      sdkconfig.Kafka
	Outbox     sdkconfig.Outbox
	LogKeyFP   sdkconfig.LogKeyFP
	MockData   sdkconfig.MockData
	Events     Events
	Upstream   Upstream
	Payout     Payout
	XuReview   XuReview
	Commission Commission
	Provider   Provider
}

func Load() (Settings, error) {
	rt := sdkconfig.Runtime{Env: os.Getenv("ENV")}
	mock := sdkconfig.MockData{Adapters: os.Getenv("MOCK_DATA")}
	if err := mock.ResolveFor(rt); err != nil {
		return Settings{}, err
	}
	return sdkconfig.Load[Settings]()
}
