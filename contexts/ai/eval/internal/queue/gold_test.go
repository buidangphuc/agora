package queue_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
)

func lab(item, who string, w float64, verdict string) queue.Label {
	return queue.Label{ItemID: item, Labeler: who, Weight: w, Mode: "blind", Criterion: "groundedness", Verdict: verdict}
}

func TestConsensusGold_EC20(t *testing.T) {
	items := []queue.PoolItem{
		{ItemID: "A", Synthetic: true},
		{ItemID: "B", Synthetic: true},
		{ItemID: "C", Synthetic: true},
		{ItemID: "D", Synthetic: true},
		{ItemID: "E", Synthetic: true},
		{ItemID: "F", Synthetic: true},
	}
	labels := []queue.Label{
		lab("A", "l1", 1, "fail"), lab("A", "l2", 1, "fail"),
		lab("B", "l1", 1, "fail"),
		lab("C", "l1", 1, "pass"), lab("C", "l2", 1, "fail"),
		lab("D", "l1", 1, "fail"), lab("D", "l3", 0, "fail"),
		{ItemID: "E", Labeler: "l1", Weight: 1, Mode: "covert", Criterion: "groundedness", Verdict: "fail"},
		{ItemID: "E", Labeler: "l2", Weight: 1, Mode: "covert", Criterion: "groundedness", Verdict: "fail"},
		{ItemID: "F", Labeler: "l1", Weight: 1, Mode: "blind", Criterion: "relevance", Verdict: "fail"},
		{ItemID: "F", Labeler: "l2", Weight: 1, Mode: "blind", Criterion: "relevance", Verdict: "fail"},
	}
	pool := queue.GoldPool("groundedness", items, labels)
	if len(pool) != 1 || pool[0].ItemID != "A" || pool[0].Expected != "fail" {
		t.Fatalf("gold pool = %+v, want only A with expected fail", pool)
	}
}

func TestConsensusIgnoresWeightZeroDisagreement_EC20(t *testing.T) {
	items := []queue.PoolItem{{ItemID: "A", Synthetic: true}}
	labels := []queue.Label{
		lab("A", "l1", 1, "pass"), lab("A", "l2", 1, "pass"), lab("A", "l3", 0, "fail"),
	}
	pool := queue.GoldPool("groundedness", items, labels)
	if len(pool) != 1 || pool[0].Expected != "pass" {
		t.Fatalf("gold pool = %+v, want A with expected pass", pool)
	}
}

func TestGeneratorItemsWithoutVerdictAreNotGold_EC20(t *testing.T) {
	items := []queue.PoolItem{{ItemID: "gen", Synthetic: true}}
	if pool := queue.GoldPool("groundedness", items, nil); len(pool) != 0 {
		t.Fatalf("gold pool = %+v, want empty", pool)
	}
}

func TestGoldVerdictPerBatchCriterion_EC27(t *testing.T) {
	items := []queue.PoolItem{
		{ItemID: "h1", Synthetic: true, HandVerdict: "fail", HandCriterion: "groundedness"},
		{ItemID: "h2", Synthetic: true, HandVerdict: "pass", HandCriterion: "relevance"},
	}
	pool := queue.GoldPool("groundedness", items, nil)
	if len(pool) != 1 || pool[0].ItemID != "h1" || pool[0].Expected != "fail" {
		t.Fatalf("gold pool for groundedness = %+v, want only h1 with expected fail", pool)
	}
	other := queue.GoldPool("relevance", items, nil)
	if len(other) != 1 || other[0].ItemID != "h2" || other[0].Expected != "pass" {
		t.Fatalf("gold pool for relevance = %+v, want only h2 with expected pass", other)
	}
}

func TestGoldPoolOneVerdictPerItem_EC27(t *testing.T) {
	items := []queue.PoolItem{{ItemID: "h1", Synthetic: true, HandVerdict: "fail", HandCriterion: "groundedness"}}
	labels := []queue.Label{lab("h1", "l1", 1, "fail"), lab("h1", "l2", 1, "fail")}
	pool := queue.GoldPool("groundedness", items, labels)
	if len(pool) != 1 {
		t.Fatalf("gold pool holds %d entries for one item, want 1", len(pool))
	}
}
