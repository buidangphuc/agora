package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/events"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func enqueueFact(ctx context.Context, ob *outbox.Store, tx pgx.Tx, aggregateType, key string, msg proto.Message) error {
	row, err := events.FactRow(ctx, aggregateType, key, msg)
	if err != nil {
		return err
	}
	if err := ob.EnqueueTx(ctx, tx, row); err != nil {
		return fmt.Errorf("enqueue fact: %w", err)
	}
	return nil
}

func enqueuePrincipalessFact(ctx context.Context, ob *outbox.Store, tx pgx.Tx, aggregateType, key string, msg proto.Message) error {
	row, err := events.PrincipalessFactRow(ctx, aggregateType, key, msg)
	if err != nil {
		return err
	}
	if err := ob.EnqueueTx(ctx, tx, row); err != nil {
		return fmt.Errorf("enqueue fact: %w", err)
	}
	return nil
}
