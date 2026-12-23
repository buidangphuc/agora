package config

import sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }
