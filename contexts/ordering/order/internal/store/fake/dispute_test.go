package fake

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestALostDisputeNeverShortensALongerTimeInTheFake(t *testing.T) {
	r := NewInMemoryReturnRepository()
	longer := time.Now().Add(30 * 24 * time.Hour)
	r.returns["ret"] = store.OrderReturn{ID: "ret", DisputeAgainUntil: &longer}
	r.disputeAgain([]string{"ret"})
	if got := r.returns["ret"].DisputeAgainUntil; got == nil || !got.Equal(longer) {
		t.Fatalf("dispute again until %v, want %v", got, longer)
	}
}
