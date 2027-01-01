package store

import (
	"context"
	"time"
)

type ItemFilter struct{ SellerID, OrderID string }

type OpenItem struct {
	ReconciliationSubject
	SellerID, OrderID            string
	Amount                       int64
	BookingMissing, CompareAgain bool
	AccountErased                bool
	OtherItemFirst               bool
	FirstSeen                    time.Time
}

func (c *PostgresCorrections) ListOpenItems(ctx context.Context, f ItemFilter, after ListPosition, limit int) ([]OpenItem, int64, error) {
	return nil, 0, nil
}
