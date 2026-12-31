package events

import (
	"context"
	"log/slog"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

type ParcelCreator interface {
	Create(ctx context.Context, eventID string, p parcel.Parcel) (bool, error)
}

type Eraser interface {
	Erase(ctx context.Context, eventID, userID string) error
}

type OrderConsumer struct{}

func NewOrderConsumer(ParcelCreator, *slog.Logger) *OrderConsumer { return &OrderConsumer{} }

func (c *OrderConsumer) Handle(context.Context, consume.Record) error { return nil }

type ErasureConsumer struct{}

func NewErasureConsumer(Eraser) *ErasureConsumer { return &ErasureConsumer{} }

func (c *ErasureConsumer) Handle(context.Context, consume.Record) error { return nil }
