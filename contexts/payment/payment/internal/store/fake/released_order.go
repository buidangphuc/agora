package fake

import (
	"context"
	"time"
)

func (s *InMemorySettlementLedger) ReleaseOrder(_ context.Context, orderID, sellerID string, at time.Time) error {
	s.ledger.Release(orderID, sellerID, at)
	return nil
}
