package config

import sdkconfig "github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
	Metrics  Metrics
}

type Metrics struct {
	Port int `env:"METRICS_PORT" default:"9467"`
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
