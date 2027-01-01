package events_test

import (
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestASettledReturnNamesItsXu(t *testing.T) {
	e := goodwill(orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, 50000, 20000)
	e.Stage = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH
	got := buildAll(t, e)
	if len(got) != 2 || got[0].GetParams().GetXu() != 20000 {
		t.Errorf("notices = %v, want the one of the buyer to name 20000 xu", got)
	}
}
