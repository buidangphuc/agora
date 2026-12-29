package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

var ErrUnknownCommand = errors.New("usage: server [resend]")

func Command(ctx context.Context, s config.Settings, args []string, out io.Writer) error {
	if len(args) != 1 || args[0] != "resend" {
		return ErrUnknownCommand
	}
	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	outStore, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		return err
	}
	n, err := store.NewPgTxWriter(pool, outStore).Resend(ctx, events.EnqueueChanged())
	if err != nil {
		return fmt.Errorf("resend after %d listings: %w", n, err)
	}
	_, err = fmt.Fprintf(out, "listings=%d\n", n)
	return err
}
