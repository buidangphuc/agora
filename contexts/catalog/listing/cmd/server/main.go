package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/app"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := config.Load()
	if err != nil {
		stop()
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		if err := app.Command(ctx, s, os.Args[1:], os.Stdout); err != nil {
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
