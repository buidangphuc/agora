package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/app"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type migrateSettings struct {
	sdkconfig.Runtime
	Postgres sdkconfig.Postgres
}

func (s migrateSettings) Validate() error {
	if strings.TrimSpace(s.Postgres.URL) == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	return s.Runtime.Validate()
}

func migrateUp(ctx context.Context) error {
	s, err := sdkconfig.Load[migrateSettings]()
	if err != nil {
		return err
	}
	files, err := fs.Sub(store.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	if err := migrate.Up(ctx, s.Postgres.URL, files); err != nil {
		host := "unknown"
		if u, perr := url.Parse(s.Postgres.URL); perr == nil && u.Host != "" {
			host = u.Host
		}
		return fmt.Errorf("migrate %s: %w", host, err)
	}
	return nil
}

func main() {
	reconcile := len(os.Args) > 1 && os.Args[1] == "reconcile"
	if len(os.Args) > 1 && !reconcile && (len(os.Args) != 3 || os.Args[1] != "migrate" || os.Args[2] != "up") {
		fmt.Fprintln(os.Stderr, "usage: server [migrate up | reconcile -from YYYY-MM-DD -to YYYY-MM-DD]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(os.Args) == 3 && !reconcile {
		if err := migrateUp(ctx); err != nil {
			stop()
			log.Fatal(err)
		}
		return
	}
	s, err := config.Load()
	if err != nil {
		stop()
		log.Fatal(err)
	}
	if reconcile {
		if err := app.Reconcile(ctx, s, os.Args[2:], os.Stdout); err != nil {
			stop()
			log.Fatal(err)
		}
		return
	}
	if err := app.Run(ctx, s); err != nil {
		stop()
		log.Fatal(err)
	}
}
