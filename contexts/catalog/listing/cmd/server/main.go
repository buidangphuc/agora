package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/app"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
)

func main() {
	openShops := len(os.Args) == 2 && os.Args[1] == "open-shops"
	if len(os.Args) > 1 && !openShops {
		fmt.Fprintln(os.Stderr, "usage: server [open-shops]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := config.Load()
	if err != nil {
		stop()
		log.Fatal(err)
	}
	if openShops {
		if err := app.OpenShops(ctx, s, os.Stdout); err != nil {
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
