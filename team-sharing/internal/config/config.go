package config

import sdkconfig "github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"

type Events struct {
	IdentityTopic        string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	ErasureConsumerGroup string `env:"KAFKA_ERASURE_CONSUMER_GROUP" default:"team-sharing-erasure"`
	LogKeyFPSecret       string `env:"LOG_KEY_FP_SECRET"`
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	Kafka    sdkconfig.Kafka
	Events   Events
	OTel     sdkconfig.OTel
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

type MigrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func LoadMigrate() (MigrateSettings, error) { return sdkconfig.Load[MigrateSettings]() }
