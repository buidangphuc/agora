package config

import (
	"errors"
	"os"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Upstream struct {
	DomainAddr   string        `env:"UPSTREAM_LISTING_ADDR"`
	OrderAddr    string        `env:"UPSTREAM_ORDER_ADDR"`
	OrderTimeout time.Duration `env:"UPSTREAM_ORDER_TIMEOUT" default:"500ms"`

	PaymentAddr    string        `env:"UPSTREAM_PAYMENT_ADDR"`
	PaymentTimeout time.Duration `env:"UPSTREAM_PAYMENT_TIMEOUT" default:"2s"`
}

func (u Upstream) Validate() error {
	var errs []error
	if strings.TrimSpace(u.DomainAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_LISTING_ADDR is required"))
	}
	if u.OrderTimeout <= 0 {
		errs = append(errs, errors.New("UPSTREAM_ORDER_TIMEOUT must be > 0"))
	}
	if strings.TrimSpace(u.PaymentAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_PAYMENT_ADDR is required"))
	}
	if u.PaymentTimeout <= 0 {
		errs = append(errs, errors.New("UPSTREAM_PAYMENT_TIMEOUT must be > 0"))
	}
	return errors.Join(errs...)
}

type Subscription struct {
	RenewalRetryWindow time.Duration `env:"SUBSCRIPTION_RENEWAL_RETRY_WINDOW" default:"1h"`
}

func (s Subscription) Validate() error {
	if s.RenewalRetryWindow <= 0 {
		return errors.New("SUBSCRIPTION_RENEWAL_RETRY_WINDOW must be > 0")
	}
	return nil
}

type NewUser struct {
	WelcomeAmount  int64         `env:"NEW_USER_WELCOME_AMOUNT" default:"20000"`
	InvitedAmount  int64         `env:"NEW_USER_INVITED_AMOUNT" default:"30000"`
	MinSpend       int64         `env:"NEW_USER_MIN_SPEND" default:"100000"`
	VoucherTTL     time.Duration `env:"NEW_USER_VOUCHER_TTL" default:"336h"`
	VerdictTimeout time.Duration `env:"NEW_USER_VERDICT_TIMEOUT" default:"30m"`
	SweepInterval  time.Duration `env:"NEW_USER_VERDICT_SWEEP_INTERVAL" default:"1m"`
	ReservationTTL time.Duration `env:"VOUCHER_RESERVATION_TTL" default:"15m"`
}

func (n NewUser) Validate() error {
	var errs []error
	for key, val := range map[string]int64{
		"NEW_USER_WELCOME_AMOUNT": n.WelcomeAmount,
		"NEW_USER_INVITED_AMOUNT": n.InvitedAmount,
	} {
		if val <= 0 {
			errs = append(errs, errors.New(key+" must be > 0"))
		}
	}
	if n.MinSpend < 0 {
		errs = append(errs, errors.New("NEW_USER_MIN_SPEND must be >= 0"))
	}
	for key, val := range map[string]time.Duration{
		"NEW_USER_VOUCHER_TTL":            n.VoucherTTL,
		"NEW_USER_VERDICT_TIMEOUT":        n.VerdictTimeout,
		"NEW_USER_VERDICT_SWEEP_INTERVAL": n.SweepInterval,
		"VOUCHER_RESERVATION_TTL":         n.ReservationTTL,
	} {
		if val <= 0 {
			errs = append(errs, errors.New(key+" must be > 0"))
		}
	}
	return errors.Join(errs...)
}

type Xu struct {
	CheckInAmount int64 `env:"XU_CHECKIN_AMOUNT" default:"200"`
}

func (x Xu) Validate() error {
	if x.CheckInAmount <= 0 {
		return errors.New("XU_CHECKIN_AMOUNT must be > 0")
	}
	return nil
}

type Ads struct {
	MaxBid    int64 `env:"MAX_AD_BID" default:"1000000"`
	MaxBudget int64 `env:"MAX_AD_BUDGET" default:"1000000000"`
	MinBid    int64 `env:"MIN_AD_BID" default:"500"`
}

func (a Ads) Validate() error {
	var errs []error
	if a.MaxBid <= 0 {
		errs = append(errs, errors.New("MAX_AD_BID must be > 0"))
	}
	if a.MaxBudget <= 0 {
		errs = append(errs, errors.New("MAX_AD_BUDGET must be > 0"))
	}
	if a.MinBid <= 0 {
		errs = append(errs, errors.New("MIN_AD_BID must be > 0"))
	}
	return errors.Join(errs...)
}

type Events struct {
	Topic string `env:"PROMOTION_EVENTS_TOPIC" default:"promotion.events"`
}

func (e Events) Validate() error {
	if strings.TrimSpace(e.Topic) == "" {
		return errors.New("PROMOTION_EVENTS_TOPIC is required")
	}
	return nil
}

type Erasure struct {
	TombstoneSecret string `env:"ERASURE_TOMBSTONE_SECRET"`
}

func (e *Erasure) ResolveFor(rt sdkconfig.Runtime) error {
	if strings.TrimSpace(e.TombstoneSecret) != "" {
		return nil
	}
	if rt.IsStrict() {
		return errors.New("ERASURE_TOMBSTONE_SECRET is required when ENV is staging or prod")
	}
	if _, set := os.LookupEnv("ERASURE_TOMBSTONE_SECRET"); set {
		return errors.New("ERASURE_TOMBSTONE_SECRET must not be empty")
	}
	e.TombstoneSecret = "local-dev-erasure-tombstone-secret"
	return nil
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
	Kafka    sdkconfig.Kafka
	Outbox   sdkconfig.Outbox
	Flags    sdkconfig.Flags
	Audit    sdkconfig.Audit
	Upstream Upstream
	Ads      Ads
	Events   Events
	NewUser  NewUser
	Xu       Xu
	Erasure  Erasure

	Subscription Subscription
}

func (s Settings) Validate() error {
	var errs []error
	if strings.TrimSpace(s.Postgres.URL) == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if strings.TrimSpace(s.Audit.Addr) == "" {
		errs = append(errs, errors.New("UPSTREAM_AUDIT_ADDR is required"))
	}
	return errors.Join(errs...)
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

type MigrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func (s MigrateSettings) Validate() error {
	if strings.TrimSpace(s.Postgres.URL) == "" {
		return errors.New("DATABASE_URL is required")
	}
	return s.Runtime.Validate()
}

func LoadMigrate() (MigrateSettings, error) { return sdkconfig.Load[MigrateSettings]() }
