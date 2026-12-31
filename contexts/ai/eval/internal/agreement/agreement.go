package agreement

import (
	"sort"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

type Label struct {
	Source  code.LabelSource
	Verdict code.Verdict
	Weight  float64
}

type Item struct {
	Judge     string
	Verdict   code.Verdict
	TraceTime time.Time
	Labels    []Label
}

type Row struct {
	Judge         string
	Day           string
	PrecisionFail *float64
	RecallFail    *float64
	Compared      int
}

type tally struct {
	compared, judgeFail, humanFail, both int
}

func consensus(ls []Label) (code.Verdict, bool) {
	var total, fail float64
	for _, l := range ls {
		if l.Weight <= 0 || (l.Source != code.SourceBatch && l.Source != code.SourceModeratorReview) {
			continue
		}
		total += l.Weight
		if l.Verdict == code.VerdictFail {
			fail += l.Weight
		}
	}
	if total == 0 {
		return "", false
	}
	if fail/total > 0.5 {
		return code.VerdictFail, true
	}
	return code.VerdictPass, true
}

func Compute(items []Item) []Row {
	type key struct{ judge, day string }
	tallies := map[key]*tally{}
	for _, it := range items {
		k := key{it.Judge, it.TraceTime.UTC().Format("2006-01-02")}
		t := tallies[k]
		if t == nil {
			t = &tally{}
			tallies[k] = t
		}
		human, ok := consensus(it.Labels)
		if !ok {
			continue
		}
		t.compared++
		jf, hf := it.Verdict == code.VerdictFail, human == code.VerdictFail
		if jf {
			t.judgeFail++
		}
		if hf {
			t.humanFail++
		}
		if jf && hf {
			t.both++
		}
	}
	rows := make([]Row, 0, len(tallies))
	for k, t := range tallies {
		r := Row{Judge: k.judge, Day: k.day, Compared: t.compared}
		if t.judgeFail > 0 {
			p := float64(t.both) / float64(t.judgeFail)
			r.PrecisionFail = &p
		}
		if t.humanFail > 0 {
			c := float64(t.both) / float64(t.humanFail)
			r.RecallFail = &c
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Judge != rows[j].Judge {
			return rows[i].Judge < rows[j].Judge
		}
		return rows[i].Day < rows[j].Day
	})
	return rows
}
