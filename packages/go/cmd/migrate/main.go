package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Getenv("DATABASE_URL"))
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string, databaseURL string) error {
	if len(args) != 1 {
		return errors.New("usage: migrate <folder of SQL files>, with the database in DATABASE_URL")
	}
	folder := os.DirFS(args[0])
	if files, err := fs.Glob(folder, "*.up.sql"); err != nil || len(files) == 0 {
		return fmt.Errorf("%s is not a folder with migrations", args[0])
	}
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	if _, err := url.Parse(databaseURL); err != nil {
		return errors.New("DATABASE_URL is not a valid address")
	}
	if err := migrate.Up(ctx, databaseURL, folder); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stopped before the end: %w", err)
	}
	return nil
}
