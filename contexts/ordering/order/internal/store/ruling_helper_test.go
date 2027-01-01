package store_test

import (
	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func buyerWins(returnID string) store.Ruling {
	return store.Ruling{
		DisputeNews: store.DisputeNews{DisputeID: uuid.NewString(), ReturnID: returnID},
		End:         store.HoldRuledForBuyer,
		Whole:       true,
	}
}
