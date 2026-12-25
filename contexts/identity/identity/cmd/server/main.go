package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/app"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "usage: server (takes no argument)")
		stop()
		os.Exit(2)
	}
	s, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Run(ctx, s); err != nil {
		log.Fatal(err)
	}
}
