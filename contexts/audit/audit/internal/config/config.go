package config

import sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres sdkconfig.Postgres
	OTel     sdkconfig.OTel
}

type migrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func Load() (Settings, error) { return sdkconfig.Load[Settings]() }

func LoadMigrate() (Settings, error) {
	m, err := sdkconfig.Load[migrateSettings]()
	return Settings{Runtime: m.Runtime, Postgres: m.Postgres}, err
}
