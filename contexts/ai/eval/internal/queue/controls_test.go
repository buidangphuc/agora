package queue_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
)

func TestControlsHonourRatios_EC01(t *testing.T) {
	for seed := uint64(1); seed <= 10; seed++ {
		p := queue.Params{
			Ordinary: ids("o", 100), GoldPool: ids("g", 30), Doubles: ids("d", 10),
			GoldRatio: 0.1, RepeatRatio: 0.1,
		}
		res := queue.Build(p, rng(seed))
		if len(res.Tasks) != 130 {
			t.Fatalf("seed %d: queue holds %d tasks, want 130", seed, len(res.Tasks))
		}
		for kind, want := range map[queue.Kind]int{queue.KindOrdinary: 100, queue.KindGold: 10, queue.KindRepeat: 10, queue.KindDouble: 10} {
			if got := countKind(res.Tasks, kind); got != want {
				t.Fatalf("seed %d: kind %s = %d, want %d", seed, kind, got, want)
			}
		}
	}
}

func TestControlCountRounding_EC24(t *testing.T) {
	if got := queue.ControlCount(0.1, 25); got != 3 {
		t.Fatalf("ControlCount(0.1, 25) = %d, want 3", got)
	}
	if got := queue.ControlCount(0.5, 7); got != 4 {
		t.Fatalf("ControlCount(0.5, 7) = %d, want 4", got)
	}
	a := queue.Build(queue.Params{Ordinary: ids("o", 25), GoldPool: ids("g", 30), GoldRatio: 0.1}, rng(1))
	if got := countKind(a.Tasks, queue.KindGold); got != 3 {
		t.Fatalf("25 ordinary at 0.1 hold %d gold tasks, want 3", got)
	}
	b := queue.Build(queue.Params{Ordinary: ids("o", 7), GoldPool: ids("g", 30), GoldRatio: 0.5}, rng(1))
	if got := countKind(b.Tasks, queue.KindGold); got != 4 {
		t.Fatalf("7 ordinary at 0.5 hold %d gold tasks, want 4", got)
	}
}

func TestControlPositionsRandom_EC02(t *testing.T) {
	seen := map[string]bool{}
	for seed := uint64(1); seed <= 20; seed++ {
		res := queue.Build(queue.Params{Ordinary: ids("o", 100), GoldPool: ids("g", 30), GoldRatio: 0.1}, rng(seed))
		pos := positions(res.Tasks, queue.KindGold)
		if len(pos) != 10 {
			t.Fatalf("seed %d: %d gold tasks, want 10", seed, len(pos))
		}
		seen[fmt.Sprint(pos)] = true
		n := len(res.Tasks)
		allFirst, allLast := true, true
		for _, p := range pos {
			if p >= n/4 {
				allFirst = false
			}
			if p < n-n/4 {
				allLast = false
			}
		}
		if allFirst || allLast {
			t.Fatalf("seed %d: gold positions %v all in the first or last quarter of %d", seed, pos, n)
		}
	}
	if len(seen) < 2 {
		t.Fatal("gold positions are identical in all 20 queues")
	}
}

func TestOrdinaryOrderShuffled_EC02(t *testing.T) {
	ord := ids("o", 50)
	res := queue.Build(queue.Params{Ordinary: ord}, rng(3))
	var got []string
	for _, tk := range res.Tasks {
		if tk.Kind == queue.KindOrdinary {
			got = append(got, tk.ItemID)
		}
	}
	if len(got) != 50 {
		t.Fatalf("ordinary tasks = %d, want 50", len(got))
	}
	if slices.Equal(got, ord) {
		t.Fatal("ordinary tasks keep the input order")
	}
	sorted := slices.Clone(got)
	slices.Sort(sorted)
	want := slices.Clone(ord)
	slices.Sort(want)
	if !slices.Equal(sorted, want) {
		t.Fatal("ordinary tasks are not exactly the input items")
	}
}

func TestRepeatGap_EC03(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		res := queue.Build(queue.Params{Ordinary: ids("o", 60), RepeatRatio: 0.1}, rng(seed))
		if got := countKind(res.Tasks, queue.KindRepeat); got != 6 {
			t.Fatalf("seed %d: %d repeat tasks, want 6", seed, got)
		}
		orig := map[string]int{}
		for i, tk := range res.Tasks {
			if tk.Kind == queue.KindOrdinary {
				orig[tk.ItemID] = i
			}
		}
		seen := map[string]bool{}
		for i, tk := range res.Tasks {
			if tk.Kind != queue.KindRepeat {
				continue
			}
			o, ok := orig[tk.ItemID]
			if !ok {
				t.Fatalf("seed %d: repeat on %s which is not an ordinary item", seed, tk.ItemID)
			}
			if i-o < 10 {
				t.Fatalf("seed %d: repeat at %d follows original at %d by %d, want >= 10", seed, i, o, i-o)
			}
			if seen[tk.ItemID] {
				t.Fatalf("seed %d: item %s repeated twice", seed, tk.ItemID)
			}
			seen[tk.ItemID] = true
		}
	}
}

func TestRepeatDroppedWhenNoRoom_EC18(t *testing.T) {
	res := queue.Build(queue.Params{Ordinary: ids("o", 8), RepeatRatio: 0.5}, rng(1))
	if got := countKind(res.Tasks, queue.KindRepeat); got != 0 {
		t.Fatalf("%d repeat tasks, want 0", got)
	}
	if len(res.Tasks) != 8 {
		t.Fatalf("queue holds %d tasks, want 8", len(res.Tasks))
	}
}

func TestMissingGoldPoolShrinksAndIsReported_EC04(t *testing.T) {
	res := queue.Build(queue.Params{Ordinary: ids("o", 100), GoldPool: ids("g", 4), GoldRatio: 0.1}, rng(1))
	if got := countKind(res.Tasks, queue.KindGold); got != 4 {
		t.Fatalf("%d gold tasks, want 4", got)
	}
	if res.GoldRequested != 10 || res.GoldPlaced != 4 {
		t.Fatalf("requested/placed = %d/%d, want 10/4", res.GoldRequested, res.GoldPlaced)
	}
	if got := queue.ShortfallGold(res.GoldRequested, []queue.Result{res}); got != 6 {
		t.Fatalf("shortfall_gold = %d, want 6", got)
	}
}

func TestGoldNotAmongOrdinary_EC04(t *testing.T) {
	ord := ids("o", 20)
	pool := append(slices.Clone(ord[:5]), ids("g", 3)...)
	res := queue.Build(queue.Params{Ordinary: ord, GoldPool: pool, GoldRatio: 0.5}, rng(1))
	for _, tk := range res.Tasks {
		if tk.Kind == queue.KindGold && slices.Contains(ord, tk.ItemID) {
			t.Fatalf("gold task %s is also an ordinary task", tk.ItemID)
		}
	}
	if got := countKind(res.Tasks, queue.KindGold); got != 3 {
		t.Fatalf("%d gold tasks, want 3", got)
	}
}

func TestGoldSyntheticOnly_EC17(t *testing.T) {
	items := []queue.PoolItem{
		{ItemID: "syn-hand", Synthetic: true, HandVerdict: "fail", HandCriterion: "groundedness"},
		{ItemID: "real-hand", Synthetic: false, HandVerdict: "fail", HandCriterion: "groundedness"},
		{ItemID: "real-cons"},
	}
	labels := []queue.Label{
		{ItemID: "real-cons", Labeler: "a1", Weight: 1, Mode: "blind", Criterion: "groundedness", Verdict: "pass"},
		{ItemID: "real-cons", Labeler: "a2", Weight: 1, Mode: "blind", Criterion: "groundedness", Verdict: "pass"},
	}
	pool := queue.GoldPool("groundedness", items, labels)
	if len(pool) != 1 || pool[0].ItemID != "syn-hand" {
		t.Fatalf("gold pool = %+v, want only syn-hand", pool)
	}
	var poolIDs []string
	for _, g := range pool {
		poolIDs = append(poolIDs, g.ItemID)
	}
	res := queue.Build(queue.Params{Ordinary: ids("o", 40), GoldPool: poolIDs, GoldRatio: 0.1}, rng(1))
	if got := queue.ShortfallGold(res.GoldRequested, []queue.Result{res}); got != 3 {
		t.Fatalf("shortfall_gold = %d, want 3 (4 requested, 1 eligible)", got)
	}
}

func TestRealOnlyBatchHasNoDoubles_EC25(t *testing.T) {
	doubles := queue.DrawDoubles(nil, 0.2, 50, rng(1))
	if len(doubles) != 0 {
		t.Fatalf("real-only batch drew %d doubles, want 0", len(doubles))
	}
	res := queue.Build(queue.Params{Ordinary: ids("o", 50), Doubles: doubles}, rng(2))
	if got := countKind(res.Tasks, queue.KindDouble); got != 0 {
		t.Fatalf("%d double tasks, want 0", got)
	}
	if got := queue.ShortfallDouble(doubles, [][]queue.Task{res.Tasks}); got != 0 {
		t.Fatalf("shortfall_double = %d, want 0", got)
	}
}

func TestDrawDoublesCountRoundedHalfUp_EC22(t *testing.T) {
	pool := ids("s", 100)
	if got := queue.DrawDoubles(pool, 0.2, 50, rng(1)); len(got) != 10 {
		t.Fatalf("drew %d doubles, want 10", len(got))
	}
	if got := queue.DrawDoubles(pool, 0.1, 25, rng(1)); len(got) != 3 {
		t.Fatalf("drew %d doubles for 0.1 x 25, want 3", len(got))
	}
	got := queue.DrawDoubles(ids("s", 4), 0.5, 50, rng(1))
	if len(got) != 4 {
		t.Fatalf("drew %d doubles from a pool of 4, want 4", len(got))
	}
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("double %s drawn twice", id)
		}
		seen[id] = true
	}
}

func TestShortfallGoldZeroBeforeQueue_EC26(t *testing.T) {
	if got := queue.ShortfallGold(10, nil); got != 0 {
		t.Fatalf("shortfall_gold before any queue = %d, want 0", got)
	}
	res := queue.Build(queue.Params{Ordinary: ids("o", 100), GoldPool: ids("g", 4), GoldRatio: 0.1}, rng(1))
	if got := queue.ShortfallGold(res.GoldRequested, []queue.Result{res}); got != 6 {
		t.Fatalf("shortfall_gold after a queue = %d, want 6", got)
	}
}

func TestShortfallGoldLargestOverQueues_EC26(t *testing.T) {
	full := queue.Result{GoldRequested: 10, GoldPlaced: 10}
	short := queue.Result{GoldRequested: 10, GoldPlaced: 7}
	if got := queue.ShortfallGold(10, []queue.Result{full, short}); got != 3 {
		t.Fatalf("shortfall_gold = %d, want 3", got)
	}
}

func TestDoublesFixedAtCreation_EC22(t *testing.T) {
	doubles := queue.DrawDoubles(ids("s", 100), 0.2, 50, rng(9))
	a := queue.Build(queue.Params{Ordinary: ids("o", 50), Doubles: doubles}, rng(1))
	b := queue.Build(queue.Params{Ordinary: ids("o", 50), Doubles: doubles}, rng(2))
	sa, sb := itemSet(a.Tasks, queue.KindDouble), itemSet(b.Tasks, queue.KindDouble)
	if len(sa) != 10 || len(sb) != 10 {
		t.Fatalf("double sets sized %d and %d, want 10", len(sa), len(sb))
	}
	for id := range sa {
		if sb[id] != 1 || sa[id] != 1 {
			t.Fatalf("double %s not held exactly once by both queues", id)
		}
	}
}

func TestDoubleReachesTwoLabellers_EC05(t *testing.T) {
	doubles := ids("d", 10)
	a := queue.Build(queue.Params{Ordinary: ids("o", 50), Doubles: doubles}, rng(1))
	b := queue.Build(queue.Params{Ordinary: ids("p", 50), Doubles: doubles}, rng(2))
	for _, d := range doubles {
		if itemSet(a.Tasks, queue.KindDouble)[d] != 1 || itemSet(b.Tasks, queue.KindDouble)[d] != 1 {
			t.Fatalf("double %s is not in both queues exactly once", d)
		}
	}
	if got := queue.ShortfallDouble(doubles, [][]queue.Task{a.Tasks, b.Tasks}); got != 0 {
		t.Fatalf("shortfall_double = %d, want 0", got)
	}
}

func TestSingleLabellerReportsDoubleShortfall_EC19(t *testing.T) {
	doubles := ids("d", 10)
	a := queue.Build(queue.Params{Ordinary: ids("o", 50), Doubles: doubles}, rng(1))
	if got := countKind(a.Tasks, queue.KindDouble); got != 10 {
		t.Fatalf("%d double tasks, want 10", got)
	}
	if got := queue.ShortfallDouble(doubles, [][]queue.Task{a.Tasks}); got != 10 {
		t.Fatalf("shortfall_double = %d, want 10", got)
	}
	if got := queue.ShortfallDouble(doubles, nil); got != 10 {
		t.Fatalf("shortfall_double with no queue = %d, want 10", got)
	}
}

func TestARepeatIsPlacedAsSoonAsTheGapFits(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		nine := queue.Build(queue.Params{Ordinary: ids("o", 9), RepeatRatio: 0.1}, rng(seed)).Tasks
		if len(nine) != 9 || countKind(nine, queue.KindRepeat) != 0 {
			t.Fatalf("seed %d: 9 tasks became %+v, want no repeat", seed, nine)
		}
		ten := queue.Build(queue.Params{Ordinary: ids("o", 10), RepeatRatio: 0.1}, rng(seed)).Tasks
		if want := (queue.Task{ItemID: ten[0].ItemID, Kind: queue.KindRepeat}); len(ten) != 11 || ten[10] != want {
			t.Fatalf("seed %d: 10 tasks became %+v, want the first item repeated at the end", seed, ten)
		}
	}
}

func TestOnlyAnOrdinaryTaskIsRepeatedInAShortQueue(t *testing.T) {
	var with, without int
	for seed := uint64(1); seed <= 20; seed++ {
		tasks := queue.Build(queue.Params{Ordinary: ids("o", 5), GoldPool: ids("g", 5), GoldRatio: 1, RepeatRatio: 0.2}, rng(seed)).Tasks
		if tasks[0].Kind != queue.KindOrdinary {
			without++
			if len(tasks) != 10 {
				t.Fatalf("seed %d: a control was repeated in %+v", seed, tasks)
			}
			continue
		}
		with++
		if want := (queue.Task{ItemID: tasks[0].ItemID, Kind: queue.KindRepeat}); len(tasks) != 11 || tasks[10] != want {
			t.Fatalf("seed %d: queue = %+v, want the first item repeated at the end", seed, tasks)
		}
	}
	if with == 0 || without == 0 {
		t.Fatalf("%d queues start with an ordinary task and %d with a control, want both", with, without)
	}
}
