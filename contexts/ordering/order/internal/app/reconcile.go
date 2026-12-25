package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
	stock "github.com/buidangphuc/agora/contexts/ordering/order/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

func newReconciliation(pool *pgxpool.Pool, listing stock.Listing, logger *slog.Logger) (*reconcile.Job, error) {
	return reconcile.New(reconcile.Options{
		Pool: pool, Rules: stock.Rules, Check: stock.Stock(store.NewPostgresSagaRepository(pool), listing), Logger: logger,
	})
}

// Reconcile compares the stock of orders over the period in args and prints the differences.
func Reconcile(ctx context.Context, s config.Settings, args []string, out io.Writer) error {
	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	clients, err := upstream.DialAll(s)
	if err != nil {
		return err
	}
	defer clients.Close()
	job, err := newReconciliation(pool, clients.Stock, logx.New(s.Runtime, serviceName))
	if err != nil {
		return err
	}
	return reconcile.Command(ctx, job, args, out)
}
