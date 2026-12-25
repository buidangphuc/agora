package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Referral struct {
	RewardXU            int64         `env:"REFERRAL_REWARD_XU" default:"10000"`
	DailyCap            int           `env:"REFERRAL_DAILY_CAP" default:"5"`
	LifetimeCap         int           `env:"REFERRAL_LIFETIME_CAP" default:"50"`
	HoldSameShopOrders  int           `env:"REFERRAL_HOLD_SAME_SHOP_ORDERS" default:"3"`
	HoldSignupBurst     int           `env:"REFERRAL_HOLD_SIGNUP_BURST" default:"5"`
	RedeemMaxAccountAge time.Duration `env:"REFERRAL_REDEEM_MAX_ACCOUNT_AGE" default:"168h"`
	SweepInterval       time.Duration `env:"REFERRAL_RELEASE_SWEEP_INTERVAL" default:"1m"`
	CapTimezone         string        `env:"REFERRAL_CAP_TIMEZONE" default:"Asia/Ho_Chi_Minh"`
	IdentityTopic       string        `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	OrderTopic          string        `env:"ORDER_EVENTS_TOPIC" default:"order.events"`
	EventsTopic         string        `env:"REFERRAL_EVENTS_TOPIC" default:"referral.events"`
	IdentityGroup       string        `env:"REFERRAL_IDENTITY_CONSUMER_GROUP" default:"referral.identity"`
	OrderGroup          string        `env:"REFERRAL_ORDER_CONSUMER_GROUP" default:"referral.order"`
	IdentityDLQTopic    string        `env:"REFERRAL_IDENTITY_DLQ_TOPIC" default:"identity.events.referral-signup.dlq"`
	OrderDLQTopic       string        `env:"REFERRAL_ORDER_DLQ_TOPIC" default:"order.events.referral.dlq"`
	ErasureGroup        string        `env:"REFERRAL_ERASURE_CONSUMER_GROUP" default:"referral.erasure"`
	ErasureDLQTopic     string        `env:"REFERRAL_ERASURE_DLQ_TOPIC" default:"identity.events.referral.dlq"`
	LogKeyFPSecret      string        `env:"LOG_KEY_FP_SECRET"`
}

func (r Referral) Location() (*time.Location, error) {
	return time.LoadLocation(r.CapTimezone)
}

func (r Referral) Validate() error {
	var errs []error
	if r.RewardXU <= 0 {
		errs = append(errs, errors.New("REFERRAL_REWARD_XU must be > 0"))
	}
	if r.DailyCap <= 0 {
		errs = append(errs, errors.New("REFERRAL_DAILY_CAP must be > 0"))
	}
	if r.LifetimeCap <= 0 {
		errs = append(errs, errors.New("REFERRAL_LIFETIME_CAP must be > 0"))
	}
	if r.HoldSameShopOrders < 2 {
		errs = append(errs, errors.New("REFERRAL_HOLD_SAME_SHOP_ORDERS must be > 1"))
	}
	if r.HoldSignupBurst < 2 {
		errs = append(errs, errors.New("REFERRAL_HOLD_SIGNUP_BURST must be > 1"))
	}
	if r.RedeemMaxAccountAge <= 0 {
		errs = append(errs, errors.New("REFERRAL_REDEEM_MAX_ACCOUNT_AGE must be > 0"))
	}
	if r.SweepInterval <= 0 {
		errs = append(errs, errors.New("REFERRAL_RELEASE_SWEEP_INTERVAL must be > 0"))
	}
	if _, err := r.Location(); err != nil {
		errs = append(errs, fmt.Errorf("REFERRAL_CAP_TIMEZONE: %w", err))
	}
	for key, val := range map[string]string{
		"IDENTITY_EVENTS_TOPIC":            r.IdentityTopic,
		"ORDER_EVENTS_TOPIC":               r.OrderTopic,
		"REFERRAL_EVENTS_TOPIC":            r.EventsTopic,
		"REFERRAL_IDENTITY_CONSUMER_GROUP": r.IdentityGroup,
		"REFERRAL_ORDER_CONSUMER_GROUP":    r.OrderGroup,
		"REFERRAL_IDENTITY_DLQ_TOPIC":      r.IdentityDLQTopic,
		"REFERRAL_ORDER_DLQ_TOPIC":         r.OrderDLQTopic,
		"REFERRAL_ERASURE_CONSUMER_GROUP":  r.ErasureGroup,
		"REFERRAL_ERASURE_DLQ_TOPIC":       r.ErasureDLQTopic,
	} {
		if strings.TrimSpace(val) == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
	}
	return errors.Join(errs...)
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
	Audit    sdkconfig.Audit
	Referral Referral
	Erasure  Erasure
}

func (s Settings) Validate() error {
	if strings.TrimSpace(s.Audit.Addr) == "" {
		return errors.New("UPSTREAM_AUDIT_ADDR is required")
	}
	return nil
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

type MigrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func LoadMigrate() (MigrateSettings, error) { return sdkconfig.Load[MigrateSettings]() }
