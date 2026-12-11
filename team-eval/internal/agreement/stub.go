package agreement

import "time"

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

func Compute(items []Item) []Row { return nil }
