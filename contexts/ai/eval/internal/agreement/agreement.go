package agreement

import (
	"sort"
	"time"
)

type Label struct {
	Source  string
	Verdict string
	Weight  float64
}

type Item struct {
	Judge     string
	Verdict   string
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

func consensus(ls []Label) (string, bool) {
	var total, fail float64
	for _, l := range ls {
		if l.Weight <= 0 || (l.Source != "batch" && l.Source != "moderator_review") {
			continue
		}
		total += l.Weight
		if l.Verdict == "fail" {
			fail += l.Weight
		}
	}
	if total == 0 {
		return "", false
	}
	if fail/total > 0.5 {
		return "fail", true
	}
	return "pass", true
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
		jf, hf := it.Verdict == "fail", human == "fail"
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
