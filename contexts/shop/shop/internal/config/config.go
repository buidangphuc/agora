package config

import (
	"errors"
	"strings"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Shop struct {
	EventsTopic     string `env:"SHOP_EVENTS_TOPIC" default:"shop.events"`
	IdentityTopic   string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	ErasureGroup    string `env:"SHOP_ERASURE_CONSUMER_GROUP" default:"shop.erasure"`
	ErasureDLQTopic string `env:"SHOP_ERASURE_DLQ_TOPIC" default:"identity.events.shop.dlq"`
}

func (s Shop) Validate() error {
	var errs []error
	for key, val := range map[string]string{
		"SHOP_EVENTS_TOPIC":           s.EventsTopic,
		"IDENTITY_EVENTS_TOPIC":       s.IdentityTopic,
		"SHOP_ERASURE_CONSUMER_GROUP": s.ErasureGroup,
		"SHOP_ERASURE_DLQ_TOPIC":      s.ErasureDLQTopic,
	} {
		if strings.TrimSpace(val) == "" {
			errs = append(errs, errors.New(key+" is required"))
		}
	}
	return errors.Join(errs...)
}

type Storage struct {
	Endpoint       string `env:"STORAGE_ENDPOINT"`
	PublicEndpoint string `env:"STORAGE_PUBLIC_ENDPOINT"`
	Bucket         string `env:"STORAGE_BUCKET" default:"shop-images"`
	AccessKey      string `env:"STORAGE_ACCESS_KEY"`
	SecretKey      string `env:"STORAGE_SECRET_KEY"`
	Region         string `env:"STORAGE_REGION" default:"us-east-1"`
	UseSSL         bool   `env:"STORAGE_USE_SSL" default:"false"`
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
	return errors.Join(errs...)
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
	Kafka    sdkconfig.Kafka
	Outbox   sdkconfig.Outbox
	Audit    sdkconfig.Audit
	Storage  Storage
	Shop     Shop
}

func (s Settings) Validate() error {
	if strings.TrimSpace(s.Audit.Addr) == "" {
		return errors.New("UPSTREAM_AUDIT_ADDR is required")
	}
	return nil
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
