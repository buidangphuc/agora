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

func (r *undoRig) wins(returnID string) store.Ruling {
	ruling := buyerWins(returnID)
	if open := r.stored(returnID).Holds.Open(); open != nil {
		ruling.DisputeID, ruling.Version = open.DisputeID, 2
	}
	return ruling
}
