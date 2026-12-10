package queue

import "math/rand/v2"

type Kind string

const (
	KindOrdinary Kind = "ordinary"
	KindGold     Kind = "gold"
	KindRepeat   Kind = "repeat"
	KindDouble   Kind = "double"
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
	HandVerdict   string
	HandCriterion string
}

type Label struct {
	ItemID    string
	Labeler   string
	Weight    float64
	Mode      string
	Criterion string
	Verdict   string
}

type GoldItem struct {
	ItemID   string
	Expected string
}

func ControlCount(ratio float64, n int) int { panic("not implemented") }

func Build(p Params, rng *rand.Rand) Result { panic("not implemented") }

func DrawDoubles(syntheticPool []string, ratio float64, batchSize int, rng *rand.Rand) []string {
	panic("not implemented")
}

func GoldPool(criterion string, items []PoolItem, labels []Label) []GoldItem {
	panic("not implemented")
}

func ShortfallGold(requested int, built []Result) int { panic("not implemented") }

func ShortfallDouble(doubles []string, queues [][]Task) int { panic("not implemented") }
