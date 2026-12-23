package config

import (
	"errors"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
	Kafka    sdkconfig.Kafka
	LogKeyFP sdkconfig.LogKeyFP
	Metrics  Metrics
	Eval     Eval
	Langfuse Langfuse
	Upstream Upstream
	Events   Events
}

type Metrics struct {
	Port int `env:"METRICS_PORT" default:"9467"`
}

type Eval struct {
	RealLabelRetentionDays int           `env:"EVAL_REAL_LABEL_RETENTION_DAYS" default:"90"`
	MinGoldAccuracy        float64       `env:"EVAL_MIN_GOLD_ACCURACY" default:"0.8"`
	MinSelfConsistency     float64       `env:"EVAL_MIN_SELF_CONSISTENCY" default:"0.8"`
	MinKappa               float64       `env:"EVAL_MIN_KAPPA" default:"0.4"`
	MinControlSamples      int           `env:"EVAL_MIN_CONTROL_SAMPLES" default:"5"`
	LangfusePollInterval   time.Duration `env:"EVAL_LANGFUSE_POLL_INTERVAL" default:"60s"`
	ConsentSweepInterval   time.Duration `env:"EVAL_CONSENT_SWEEP_INTERVAL" default:"24h"`
	AnalyticsPullInterval  time.Duration `env:"EVAL_ANALYTICS_PULL_INTERVAL" default:"300s"`
	RetentionSweepInterval time.Duration `env:"EVAL_RETENTION_SWEEP_INTERVAL" default:"1h"`
	ReviewSampleRate       float64       `env:"EVAL_REVIEW_SAMPLE_RATE" default:"0.05"`
	AnalyticsExportDir     string        `env:"EVAL_ANALYTICS_EXPORT_DIR" default:"/exports/analytics"`
	PseudonymKey           string        `env:"EVAL_PSEUDONYM_KEY"`
	UserHMACKey            string        `env:"EVAL_USER_HMAC_KEY"`
	ROPassword             string        `env:"EVAL_RO_PASSWORD" default:"eval_ro_local"`
	PendingFeedbackTTL     time.Duration `env:"EVAL_PENDING_FEEDBACK_TTL" default:"24h"`
}

func (e Eval) ResolveFor(rt sdkconfig.Runtime) error {
	if !rt.IsStrict() {
		return nil
	}
	var errs []error
	if strings.TrimSpace(e.UserHMACKey) == "" {
		errs = append(errs, errors.New("EVAL_USER_HMAC_KEY is required when ENV is staging or prod"))
	}
	if strings.TrimSpace(e.PseudonymKey) == "" {
		errs = append(errs, errors.New("EVAL_PSEUDONYM_KEY is required when ENV is staging or prod"))
	}
	return errors.Join(errs...)
}

type Langfuse struct {
	BaseURL   string `env:"LANGFUSE_BASE_URL" default:"http://localhost:3030"`
	PublicKey string `env:"LANGFUSE_PUBLIC_KEY"`
	SecretKey string `env:"LANGFUSE_SECRET_KEY"`
}

type Upstream struct {
	IdentityAddr string `env:"UPSTREAM_IDENTITY_ADDR" default:"localhost:50053"`
}

type Events struct {
	IdentityTopic string `env:"KAFKA_IDENTITY_TOPIC" default:"identity.events"`
	ErasureGroup  string `env:"KAFKA_ERASURE_GROUP" default:"team-eval-erasure"`
}

type migrateSettings struct {
	sdkconfig.Runtime
	Postgres   sdkconfig.Postgres
	ROPassword string `env:"EVAL_RO_PASSWORD" default:"eval_ro_local"`
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

func LoadMigrate() (Settings, error) {
	m, err := sdkconfig.Load[migrateSettings]()
	return Settings{Runtime: m.Runtime, Postgres: m.Postgres, Eval: Eval{ROPassword: m.ROPassword}}, err
}
