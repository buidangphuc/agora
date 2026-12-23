package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
)

func main() { os.Exit(run()) }

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	s, err := config.Load()
	if err != nil {
		slog.Error("load settings", "err", err)
		return 1
	}
	if err := app.RunConsumer(ctx, s); err != nil {
		slog.Error("analytics consumer exited with error", "err", err)
		return 1
	}
	return 0
}
