package config

import (
	"errors"
	"strings"
	"time"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Logistics struct {
	EventsTopic     string        `env:"LOGISTICS_EVENTS_TOPIC" default:"logistics.events"`
	OrderTopic      string        `env:"ORDER_EVENTS_TOPIC" default:"order.events"`
	OrderGroup      string        `env:"LOGISTICS_ORDER_CONSUMER_GROUP" default:"logistics.orders"`
	OrderDLQTopic   string        `env:"LOGISTICS_ORDER_DLQ_TOPIC" default:"order.events.logistics.dlq"`
	IdentityTopic   string        `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	ErasureGroup    string        `env:"LOGISTICS_ERASURE_CONSUMER_GROUP" default:"logistics.erasure"`
	ErasureDLQTopic string        `env:"LOGISTICS_ERASURE_DLQ_TOPIC" default:"identity.events.logistics.dlq"`
	StuckAfter      time.Duration `env:"PARCEL_STUCK_AFTER" default:"72h"`
}

func (l Logistics) Validate() error {
	var errs []error
	for key, val := range map[string]string{
		"LOGISTICS_EVENTS_TOPIC":           l.EventsTopic,
		"ORDER_EVENTS_TOPIC":               l.OrderTopic,
		"LOGISTICS_ORDER_CONSUMER_GROUP":   l.OrderGroup,
		"LOGISTICS_ORDER_DLQ_TOPIC":        l.OrderDLQTopic,
		"IDENTITY_EVENTS_TOPIC":            l.IdentityTopic,
		"LOGISTICS_ERASURE_CONSUMER_GROUP": l.ErasureGroup,
		"LOGISTICS_ERASURE_DLQ_TOPIC":      l.ErasureDLQTopic,
	} {
		if strings.TrimSpace(val) == "" {
			errs = append(errs, errors.New(key+" is required"))
		}
	}
	if l.StuckAfter <= 0 {
		errs = append(errs, errors.New("PARCEL_STUCK_AFTER must be above zero"))
	}
	return errors.Join(errs...)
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

func (s Settings) Validate() error {
	if strings.TrimSpace(s.Audit.Addr) == "" {
		return errors.New("UPSTREAM_AUDIT_ADDR is required")
	}
	return nil
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
