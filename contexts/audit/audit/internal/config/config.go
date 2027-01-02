package config

import (
	"errors"
	"strings"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Erasure struct {
	Topic    string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	Group    string `env:"AUDIT_ERASURE_CONSUMER_GROUP" default:"audit.erasure"`
	DLQTopic string `env:"AUDIT_ERASURE_DLQ_TOPIC" default:"identity.events.audit.dlq"`
}

func (e Erasure) Validate() error {
	var errs []error
	for key, val := range map[string]string{
		"IDENTITY_EVENTS_TOPIC":        e.Topic,
		"AUDIT_ERASURE_CONSUMER_GROUP": e.Group,
		"AUDIT_ERASURE_DLQ_TOPIC":      e.DLQTopic,
	} {
		if strings.TrimSpace(val) == "" {
			errs = append(errs, errors.New(key+" is required"))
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
	Erasure  Erasure
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
