package store

import (
	"embed"
	"io/fs"
	"os"
	"strings"
	"testing/fstest"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const (
	roPasswordEnv  = "EVAL_RO_PASSWORD"
	roLocalDefault = "eval_ro_local"
	roMarker       = "__EVAL_RO_PASSWORD__"
)

func Migrations() fs.FS {
	return MigrationsFor(os.Getenv(roPasswordEnv))
}

func MigrationsFor(password string) fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err)
	}
	if password == "" {
		password = roLocalDefault
	}
	quoted := strings.ReplaceAll(password, "'", "''")
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		panic(err)
	}
	out := fstest.MapFS{}
	for _, e := range entries {
		b, err := fs.ReadFile(sub, e.Name())
		if err != nil {
			panic(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(string(b), roMarker, quoted))}
	}
	return out
}
