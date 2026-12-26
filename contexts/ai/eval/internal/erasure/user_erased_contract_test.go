package erasure_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestTheErasureThatIdentityProducesDeletesTheDataOfThatBuyer(t *testing.T) {
	value := testkit.GoldenEvent(t, "../../../../identity/identity/internal/identity/testdata/user_erased.golden.json",
		&eventsv1.EventEnvelope{}, &identityv1.UserErased{})
	pool := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, pool, "user-1", sc, "t-gone")
	if err := newConsumer(pool, sc, metrics.New()).Handle(t.Context(), consume.Record{Value: value}); err != nil {
		t.Fatal(err)
	}
	if n := buyerRows(t, pool, "user-1", "t-gone"); n != 0 {
		t.Errorf("erased buyer rows = %d, want 0", n)
	}
	if sc.has("score-t-gone") {
		t.Error("human_* Langfuse score of the erased buyer still present")
	}
}
