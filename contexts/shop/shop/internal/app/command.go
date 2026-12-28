package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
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
	n, err := store.NewPostgres(pool).Resend(ctx)
	if err != nil {
		return fmt.Errorf("resend after %d shops: %w", n, err)
	}
	_, err = fmt.Fprintf(out, "shops=%d\n", n)
	return err
}
