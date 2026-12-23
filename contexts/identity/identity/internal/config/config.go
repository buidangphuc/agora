package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Events struct {
	IdentityTopic string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
}

type OutboxPurge struct {
	Retention time.Duration `env:"OUTBOX_PURGE_RETENTION" default:"168h"`
	Interval  time.Duration `env:"OUTBOX_PURGE_INTERVAL" default:"1h"`
}

func (o OutboxPurge) Validate() error {
	var errs []error
	if o.Retention <= 0 {
		errs = append(errs, errors.New("OUTBOX_PURGE_RETENTION must be > 0"))
	}
	if o.Interval <= 0 {
		errs = append(errs, errors.New("OUTBOX_PURGE_INTERVAL must be > 0"))
	}
	return errors.Join(errs...)
}

type JWT struct {
	PrivateKey   string `env:"JWT_PRIVATE_KEY"`
	KID          string `env:"JWT_KID"`
	JWKSHTTPPort int    `env:"JWKS_HTTP_PORT" default:"50063"`
	TTLSeconds   int    `env:"JWT_TTL_SECONDS" default:"3600"`
}

func (j JWT) Validate() error {
	var errs []error
	if strings.TrimSpace(j.PrivateKey) == "" {
		errs = append(errs, errors.New("JWT_PRIVATE_KEY is required (PEM-encoded RSA private key)"))
	}
	if strings.TrimSpace(j.KID) == "" {
		errs = append(errs, errors.New("JWT_KID is required"))
	}
	if j.JWKSHTTPPort <= 0 || j.JWKSHTTPPort > 65535 {
		errs = append(errs, fmt.Errorf("JWKS_HTTP_PORT out of range: %d", j.JWKSHTTPPort))
	}
	if j.TTLSeconds <= 0 {
		errs = append(errs, fmt.Errorf("JWT_TTL_SECONDS must be > 0: %d", j.TTLSeconds))
	}
	return errors.Join(errs...)
}

func (j JWT) ResolveFor(rt sdkconfig.Runtime) error {
	if !rt.IsStrict() {
		return nil
	}
	pub := publicKeyOf(j.PrivateKey)
	return requireNonDevSigningKey(rt, j.KID, pub)
}

const (
	MinRefreshTokenSecretLen = 32
	devRefreshTokenSecret    = "local-dev-refresh-token-hmac-secret" //nolint:gosec // refused outside local
)

type RefreshToken struct {
	HMACSecret string `env:"REFRESH_TOKEN_HMAC_SECRET"`
}

func (r RefreshToken) Validate() error {
	if len(strings.TrimSpace(r.HMACSecret)) < MinRefreshTokenSecretLen {
		return fmt.Errorf("REFRESH_TOKEN_HMAC_SECRET is required and must be at least %d characters", MinRefreshTokenSecretLen)
	}
	return nil
}

func (r RefreshToken) ResolveFor(rt sdkconfig.Runtime) error {
	if rt.IsStrict() && strings.TrimSpace(r.HMACSecret) == devRefreshTokenSecret {
		return fmt.Errorf("refusing to start: REFRESH_TOKEN_HMAC_SECRET is the development secret committed to the repository, which is not allowed in a strict ENV (ENV=%q); provision a real secret (Vault svc/team-identity/config)", rt.Env)
	}
	return nil
}

const MinSeedAdminPasswordLen = 12

type SeedAdmin struct {
	Enabled  bool   `env:"SEED_ADMIN_ENABLED" default:"false"`
	Username string `env:"SEED_ADMIN_USERNAME" default:"admin"`
	Password string `env:"SEED_ADMIN_PASSWORD"`
}

func (s SeedAdmin) Validate() error {
	if !s.Enabled {
		return nil
	}
	var errs []error
	if strings.TrimSpace(s.Username) == "" {
		errs = append(errs, errors.New("SEED_ADMIN_USERNAME must not be empty when SEED_ADMIN_ENABLED=true"))
	}
	if len(s.Password) < MinSeedAdminPasswordLen {
		errs = append(errs, fmt.Errorf("SEED_ADMIN_PASSWORD is required and must be at least %d characters when SEED_ADMIN_ENABLED=true", MinSeedAdminPasswordLen))
	}
	return errors.Join(errs...)
}

type PasswordReset struct {
	ExposeToken bool `env:"PASSWORD_RESET_EXPOSE_TOKEN" default:"false"`
}

func (p PasswordReset) ResolveFor(rt sdkconfig.Runtime) error {
	if p.ExposeToken && rt.IsStrict() {
		return fmt.Errorf("PASSWORD_RESET_EXPOSE_TOKEN must not be enabled when ENV is %q (staging or production)", rt.Env)
	}
	return nil
}

type Upstream struct {
	AuditAddr   string `env:"UPSTREAM_AUDIT_ADDR"`
	OrderAddr   string `env:"UPSTREAM_ORDER_ADDR"`
	PaymentAddr string `env:"UPSTREAM_PAYMENT_ADDR"`
}

func (u Upstream) Validate() error {
	var errs []error
	for _, c := range []struct{ key, val string }{
		{"UPSTREAM_AUDIT_ADDR", u.AuditAddr},
		{"UPSTREAM_ORDER_ADDR", u.OrderAddr},
		{"UPSTREAM_PAYMENT_ADDR", u.PaymentAddr},
	} {
		if strings.TrimSpace(c.val) == "" {
			errs = append(errs, fmt.Errorf("%s is required", c.key))
		}
	}
	return errors.Join(errs...)
}

type AccountDeletion struct {
	CancelWindow  time.Duration `env:"ACCOUNT_DELETION_CANCEL_WINDOW" default:"48h"`
	SweepInterval time.Duration `env:"ACCOUNT_ERASURE_SWEEP_INTERVAL" default:"1h"`
}

func (a AccountDeletion) Validate() error {
	var errs []error
	if a.CancelWindow <= 0 {
		errs = append(errs, errors.New("ACCOUNT_DELETION_CANCEL_WINDOW must be > 0"))
	}
	if a.SweepInterval <= 0 {
		errs = append(errs, errors.New("ACCOUNT_ERASURE_SWEEP_INTERVAL must be > 0"))
	}
	return errors.Join(errs...)
}

type Retention struct {
	Session        time.Duration `env:"SESSION_RETENTION" default:"720h"`
	LoginHistory   time.Duration `env:"LOGIN_HISTORY_RETENTION" default:"4320h"`
	SweepInterval  time.Duration `env:"SESSION_SWEEP_INTERVAL" default:"1h"`
	SweepBatchSize int           `env:"SESSION_SWEEP_BATCH_SIZE" default:"500"`
}

func (r Retention) Validate() error {
	var errs []error
	for _, c := range []struct {
		key string
		ok  bool
	}{
		{"SESSION_RETENTION", r.Session > 0},
		{"LOGIN_HISTORY_RETENTION", r.LoginHistory > 0},
		{"SESSION_SWEEP_INTERVAL", r.SweepInterval > 0},
		{"SESSION_SWEEP_BATCH_SIZE", r.SweepBatchSize > 0},
	} {
		if !c.ok {
			errs = append(errs, fmt.Errorf("%s must be > 0", c.key))
		}
	}
	return errors.Join(errs...)
}

type Handoff struct {
	TTLOverride time.Duration `env:"HANDOFF_TTL_OVERRIDE"`
}

func (h Handoff) ResolveFor(rt sdkconfig.Runtime) error {
	if h.TTLOverride < 0 {
		return errors.New("HANDOFF_TTL_OVERRIDE must not be negative")
	}
	if h.TTLOverride != 0 && rt.Env != "test" {
		return fmt.Errorf("HANDOFF_TTL_OVERRIDE is only accepted when ENV is %q, got %q", "test", rt.Env)
	}
	return nil
}

type SellerTerms struct {
	Versions []string `env:"SELLER_TERMS_VERSIONS"`
}

func (s SellerTerms) Validate() error {
	for _, v := range s.Versions {
		if v != "" {
			return nil
		}
	}
	return errors.New("SELLER_TERMS_VERSIONS is required (comma-separated accepted terms versions)")
}

func requireVersions(key string, versions []string) error {
	for _, v := range versions {
		if strings.TrimSpace(v) != "" {
			return nil
		}
	}
	return fmt.Errorf("%s is required (comma-separated versions, first entry is current)", key)
}

type LegalTerms struct {
	Versions []string `env:"LEGAL_TERMS_VERSIONS"`
}

func (l LegalTerms) Validate() error { return requireVersions("LEGAL_TERMS_VERSIONS", l.Versions) }

type PrivacyPolicy struct {
	Versions []string `env:"PRIVACY_POLICY_VERSIONS"`
}

func (p PrivacyPolicy) Validate() error {
	return requireVersions("PRIVACY_POLICY_VERSIONS", p.Versions)
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres        sdkconfig.Postgres
	Kafka           sdkconfig.Kafka
	LogKeyFP        sdkconfig.LogKeyFP
	OTel            sdkconfig.OTel
	Outbox          sdkconfig.Outbox
	OutboxPurge     OutboxPurge
	Events          Events
	JWT             JWT
	RefreshToken    RefreshToken
	SeedAdmin       SeedAdmin
	PasswordReset   PasswordReset
	Upstream        Upstream
	Retention       Retention
	Handoff         Handoff
	SellerTerms     SellerTerms
	LegalTerms      LegalTerms
	PrivacyPolicy   PrivacyPolicy
	AccountDeletion AccountDeletion
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

type MigrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func LoadMigrate() (MigrateSettings, error) { return sdkconfig.Load[MigrateSettings]() }
