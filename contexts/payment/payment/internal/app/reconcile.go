package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/config"
	money "github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/upstream"
)

func newReconciliation(pool *pgxpool.Pool, orders money.Orders, logger *slog.Logger) (*reconcile.Job, error) {
	return reconcile.New(reconcile.Options{
		Pool: pool, Rules: money.Rules, Check: money.Money(orders, store.NewReconcileBooks(pool)), Logger: logger,
	})
}

// Reconcile compares the books over the period in args and prints the differences.
func Reconcile(ctx context.Context, s config.Settings, args []string, out io.Writer) error {
	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	orders, conn, err := upstream.DialOrderService(s.Upstream.OrderAddr)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	job, err := newReconciliation(pool, orders, logx.New(s.Runtime, serviceName))
	if err != nil {
		return err
	}
	return reconcile.Command(ctx, job, args, out)
}
