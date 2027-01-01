package fake

import (
	"context"
	"time"
)

func (s *InMemorySettlementLedger) ReleaseOrder(_ context.Context, orderID, _ string, _ time.Time) error {
	s.ledger.Release(orderID)
	return nil
}
