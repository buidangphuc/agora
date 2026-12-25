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
	reconcile := len(os.Args) > 1 && os.Args[1] == "reconcile"
	if len(os.Args) > 1 && !reconcile {
		fmt.Fprintln(os.Stderr, "usage: server [reconcile -from YYYY-MM-DD -to YYYY-MM-DD]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
