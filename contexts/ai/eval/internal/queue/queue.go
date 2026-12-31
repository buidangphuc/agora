package queue

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

type Kind = code.ItemKind

const (
	KindOrdinary = code.ItemOrdinary
	KindGold     = code.ItemGold
	KindRepeat   = code.ItemRepeat
	KindDouble   = code.ItemDouble
)

type Task struct {
	ItemID string
	Kind   Kind
}

type Params struct {
	Ordinary    []string
	GoldPool    []string
	Doubles     []string
	GoldRatio   float64
	RepeatRatio float64
}

type Result struct {
	Tasks         []Task
	GoldRequested int
	GoldPlaced    int
}

type PoolItem struct {
	ItemID        string
	Synthetic     bool
	HandVerdict   code.Verdict
	HandCriterion string
}

type Label struct {
	ItemID    string
	Labeler   string
	Weight    float64
	Mode      code.LabelMode
	Criterion string
	Verdict   code.Verdict
}

type GoldItem struct {
	ItemID   string
	Expected code.Verdict
}

func ControlCount(ratio float64, n int) int {
	if ratio <= 0 || n <= 0 {
		return 0
	}
	return int(math.Floor(ratio*float64(n) + 0.5 + 1e-9))
}

const repeatGap = 10

func sample(pool []string, k int, rng *rand.Rand) []string {
	cp := slices.Clone(pool)
	rng.Shuffle(len(cp), func(i, j int) { cp[i], cp[j] = cp[j], cp[i] })
	if k > len(cp) {
		k = len(cp)
	}
	return cp[:k]
}

func Build(p Params, rng *rand.Rand) Result {
	n := len(p.Ordinary)
	ordinary := make(map[string]bool, n)
	for _, id := range p.Ordinary {
		ordinary[id] = true
	}
	var eligible []string
	for _, id := range p.GoldPool {
		if !ordinary[id] {
			eligible = append(eligible, id)
		}
	}
	requested := ControlCount(p.GoldRatio, n)
	gold := sample(eligible, requested, rng)

	seq := make([]Task, 0, n+len(gold)+len(p.Doubles))
	for _, id := range p.Ordinary {
		seq = append(seq, Task{ItemID: id, Kind: KindOrdinary})
	}
	for _, id := range gold {
		seq = append(seq, Task{ItemID: id, Kind: KindGold})
	}
	for _, id := range p.Doubles {
		seq = append(seq, Task{ItemID: id, Kind: KindDouble})
	}
	rng.Shuffle(len(seq), func(i, j int) { seq[i], seq[j] = seq[j], seq[i] })

	repeated := map[string]bool{}
	for r := ControlCount(p.RepeatRatio, n); r > 0; r-- {
		var cands []int
		for i, t := range seq {
			if t.Kind == KindOrdinary && !repeated[t.ItemID] && i+repeatGap <= len(seq) {
				cands = append(cands, i)
			}
		}
		if len(cands) == 0 {
			break
		}
		pos := cands[rng.IntN(len(cands))]
		at := pos + repeatGap + rng.IntN(len(seq)-pos-repeatGap+1)
		repeated[seq[pos].ItemID] = true
		seq = slices.Insert(seq, at, Task{ItemID: seq[pos].ItemID, Kind: KindRepeat})
	}
	return Result{Tasks: seq, GoldRequested: requested, GoldPlaced: len(gold)}
}

func DrawDoubles(syntheticPool []string, ratio float64, batchSize int, rng *rand.Rand) []string {
	return sample(syntheticPool, ControlCount(ratio, batchSize), rng)
}

func GoldPool(criterion string, items []PoolItem, labels []Label) []GoldItem {
	byItem := map[string][]Label{}
	for _, l := range labels {
		if l.Mode == code.ModeBlind && l.Criterion == criterion && l.Weight > 0 {
			byItem[l.ItemID] = append(byItem[l.ItemID], l)
		}
	}
	var out []GoldItem
	for _, it := range items {
		if !it.Synthetic {
			continue
		}
		if it.HandVerdict != "" && it.HandCriterion == criterion {
			out = append(out, GoldItem{ItemID: it.ItemID, Expected: it.HandVerdict})
			continue
		}
		ls := byItem[it.ItemID]
		labelers := map[string]bool{}
		agree := len(ls) > 0
		for _, l := range ls {
			labelers[l.Labeler] = true
			if l.Verdict != ls[0].Verdict {
				agree = false
			}
		}
		if agree && len(labelers) >= 2 {
			out = append(out, GoldItem{ItemID: it.ItemID, Expected: ls[0].Verdict})
		}
	}
	return out
}

func ShortfallGold(requested int, built []Result) int {
	worst := 0
	for _, r := range built {
		if s := requested - r.GoldPlaced; s > worst {
			worst = s
		}
	}
	return worst
}

func ShortfallDouble(doubles []string, queues [][]Task) int {
	short := 0
	for _, d := range doubles {
		held := 0
		for _, q := range queues {
			if slices.ContainsFunc(q, func(t Task) bool { return t.Kind == KindDouble && t.ItemID == d }) {
				held++
			}
		}
		if held < 2 {
			short++
		}
	}
	return short
}
