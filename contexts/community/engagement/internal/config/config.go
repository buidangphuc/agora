package config

import (
	"errors"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Upstream struct {
	OrderAddr    string `env:"UPSTREAM_ORDER_ADDR"`
	AuditAddr    string `env:"UPSTREAM_AUDIT_ADDR"`
	IdentityAddr string `env:"UPSTREAM_IDENTITY_ADDR"`
}

func (u Upstream) ResolveFor(sdkconfig.Runtime) error {
	var errs []error
	if strings.TrimSpace(u.OrderAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_ORDER_ADDR is required"))
	}
	if strings.TrimSpace(u.AuditAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_AUDIT_ADDR is required"))
	}
	if strings.TrimSpace(u.IdentityAddr) == "" {
		errs = append(errs, errors.New("UPSTREAM_IDENTITY_ADDR is required"))
	}
	return errors.Join(errs...)
}

type Events struct {
	ListingTopic  string `env:"KAFKA_LISTING_TOPIC" default:"listing.events"`
	ConsumerGroup string `env:"KAFKA_CONSUMER_GROUP" default:"engagement.feed"`
	EventsTopic   string `env:"ENGAGEMENT_EVENTS_TOPIC" default:"engagement.events"`

	IdentityTopic        string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	ErasureConsumerGroup string `env:"KAFKA_ERASURE_CONSUMER_GROUP" default:"engagement.erasure"`
}

func (e Events) Validate() error {
	var errs []error
	if strings.TrimSpace(e.ListingTopic) == "" {
		errs = append(errs, errors.New("KAFKA_LISTING_TOPIC is required"))
	}
	if strings.TrimSpace(e.ConsumerGroup) == "" {
		errs = append(errs, errors.New("KAFKA_CONSUMER_GROUP is required"))
	}
	if strings.TrimSpace(e.EventsTopic) == "" {
		errs = append(errs, errors.New("ENGAGEMENT_EVENTS_TOPIC is required"))
	}
	if strings.TrimSpace(e.IdentityTopic) == "" {
		errs = append(errs, errors.New("IDENTITY_EVENTS_TOPIC is required"))
	}
	if strings.TrimSpace(e.ErasureConsumerGroup) == "" {
		errs = append(errs, errors.New("KAFKA_ERASURE_CONSUMER_GROUP is required"))
	}
	return errors.Join(errs...)
}

type Reports struct {
	RetentionDays int           `env:"REPORT_RETENTION_DAYS" default:"730"`
	SweepInterval time.Duration `env:"REPORT_SWEEP_INTERVAL" default:"24h"`
}

func (r Reports) Validate() error {
	var errs []error
	if r.RetentionDays <= 0 {
		errs = append(errs, errors.New("REPORT_RETENTION_DAYS must be > 0"))
	}
	if r.SweepInterval <= 0 {
		errs = append(errs, errors.New("REPORT_SWEEP_INTERVAL must be > 0"))
	}
	return errors.Join(errs...)
}

type Storage struct {
	Endpoint           string `env:"STORAGE_ENDPOINT"`
	PublicEndpoint     string `env:"STORAGE_PUBLIC_ENDPOINT"`
	AccessKey          string `env:"STORAGE_ACCESS_KEY"`
	SecretKey          string `env:"STORAGE_SECRET_KEY"`
	Region             string `env:"STORAGE_REGION" default:"us-east-1"`
	UseSSL             bool   `env:"STORAGE_USE_SSL" default:"false"`
	ReviewBucket       string `env:"STORAGE_REVIEW_BUCKET" default:"review-pictures"`
	EvidenceBucket     string `env:"STORAGE_EVIDENCE_BUCKET" default:"dispute-evidence"`
	HiddenReviewBucket string `env:"STORAGE_HIDDEN_REVIEW_BUCKET" default:"hidden-pictures"`
}

func (s Storage) ResolveFor(rt sdkconfig.Runtime) error {
	var errs []error
	for _, f := range []struct{ key, val string }{
		{"STORAGE_ENDPOINT", s.Endpoint},
		{"STORAGE_ACCESS_KEY", s.AccessKey},
		{"STORAGE_SECRET_KEY", s.SecretKey},
	} {
		if strings.TrimSpace(f.val) == "" {
			errs = append(errs, errors.New(f.key+" is required"))
		} else if rt.IsStrict() && f.val == "minioadmin" {
			errs = append(errs, errors.New(f.key+" must not be the minioadmin default when ENV is staging or prod"))
		}
	}
	for _, f := range []struct{ key, val string }{
		{"STORAGE_REVIEW_BUCKET", s.ReviewBucket},
		{"STORAGE_EVIDENCE_BUCKET", s.EvidenceBucket},
		{"STORAGE_HIDDEN_REVIEW_BUCKET", s.HiddenReviewBucket},
	} {
		if strings.TrimSpace(f.val) == "" {
			errs = append(errs, errors.New(f.key+" is required"))
		}
	}
	return errors.Join(errs...)
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
	Kafka    sdkconfig.Kafka
	Outbox   sdkconfig.Outbox
	LogKeyFP sdkconfig.LogKeyFP
	Events   Events
	Upstream Upstream
	Reports  Reports
	Storage  Storage
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
