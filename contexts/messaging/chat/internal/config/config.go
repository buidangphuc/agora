package config

import (
	"errors"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type OTel struct {
	Enabled     bool   `env:"OTEL_ENABLED" default:"false"`
	Endpoint    string `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	ServiceName string `env:"OTEL_SERVICE_NAME" default:"chat"`
}

type Events struct {
	ChatTopic string `env:"KAFKA_CHAT_TOPIC" default:"chat.events"`

	IdentityTopic        string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	ErasureConsumerGroup string `env:"KAFKA_ERASURE_CONSUMER_GROUP" default:"chat.erasure"`
	LogKeyFPSecret       string `env:"LOG_KEY_FP_SECRET"`
}

type Domain struct {
	Addr string `env:"UPSTREAM_LISTING_ADDR"`
}

func (d Domain) Validate() error {
	if d.Addr == "" {
		return errors.New("UPSTREAM_LISTING_ADDR is required")
	}
	return nil
}

type Identity struct {
	Addr string `env:"UPSTREAM_IDENTITY_ADDR"`
}

func (i Identity) Validate() error {
	if i.Addr == "" {
		return errors.New("UPSTREAM_IDENTITY_ADDR is required")
	}
	return nil
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	Kafka    sdkconfig.Kafka
	Outbox   sdkconfig.Outbox
	Events   Events
	Domain   Domain
	Identity Identity
	OTel     OTel
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

type MigrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func LoadMigrate() (MigrateSettings, error) { return sdkconfig.Load[MigrateSettings]() }
