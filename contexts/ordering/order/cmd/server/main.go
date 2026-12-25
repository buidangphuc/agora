package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/app"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
)

func main() {
	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "usage: server (no arguments)")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := config.Load()
	if err != nil {
		stop()
		log.Fatal(err)
	}
	if err := app.Run(ctx, s); err != nil {
		stop()
		log.Fatal(err)
	}
}
