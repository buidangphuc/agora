package queue_test

import (
	"fmt"
	"math/rand/v2"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
)

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed*7+1)) }

func ids(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s-%d", prefix, i)
	}
	return out
}

func countKind(ts []queue.Task, k queue.Kind) int {
	n := 0
	for _, t := range ts {
		if t.Kind == k {
			n++
		}
	}
	return n
}

func positions(ts []queue.Task, k queue.Kind) []int {
	var out []int
	for i, t := range ts {
		if t.Kind == k {
			out = append(out, i)
		}
	}
	return out
}

func itemSet(ts []queue.Task, k queue.Kind) map[string]int {
	m := map[string]int{}
	for _, t := range ts {
		if t.Kind == k {
			m[t.ItemID]++
		}
	}
	return m
}
