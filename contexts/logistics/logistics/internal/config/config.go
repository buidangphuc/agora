package config

import (
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Logistics struct {
	EventsTopic     string        `env:"LOGISTICS_EVENTS_TOPIC"`
	OrderTopic      string        `env:"ORDER_EVENTS_TOPIC"`
	OrderGroup      string        `env:"LOGISTICS_ORDER_CONSUMER_GROUP"`
	OrderDLQTopic   string        `env:"LOGISTICS_ORDER_DLQ_TOPIC"`
	IdentityTopic   string        `env:"IDENTITY_EVENTS_TOPIC"`
	ErasureGroup    string        `env:"LOGISTICS_ERASURE_CONSUMER_GROUP"`
	ErasureDLQTopic string        `env:"LOGISTICS_ERASURE_DLQ_TOPIC"`
	StuckAfter      time.Duration `env:"PARCEL_STUCK_AFTER"`
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres  sdkconfig.Postgres
	OTel      sdkconfig.OTel
	Kafka     sdkconfig.Kafka
	Outbox    sdkconfig.Outbox
	Audit     sdkconfig.Audit
	Logistics Logistics
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
