package snapshot

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

var errPage = errors.New("langfuse unavailable")

type pagedLangfuse struct {
	langfuse.API
	traces     [][]langfuse.Trace
	scores     [][]langfuse.Score
	failPage   int
	traceCalls []langfuse.TracesQuery
	scoreCalls []langfuse.ScoresQuery
}

func (f *pagedLangfuse) ListTraces(_ context.Context, q langfuse.TracesQuery) (langfuse.TracePage, error) {
	f.traceCalls = append(f.traceCalls, q)
	if q.Page == f.failPage {
		return langfuse.TracePage{}, errPage
	}
	return langfuse.TracePage{Traces: f.traces[q.Page-1], TotalPages: len(f.traces)}, nil
}

func (f *pagedLangfuse) ListScores(_ context.Context, q langfuse.ScoresQuery) (langfuse.ScorePage, error) {
	f.scoreCalls = append(f.scoreCalls, q)
	if q.Page == f.failPage {
		return langfuse.ScorePage{}, errPage
	}
	return langfuse.ScorePage{Scores: f.scores[q.Page-1], TotalPages: len(f.scores)}, nil
}

func TestEveryScorePageOfATraceIsRead(t *testing.T) {
	human := []langfuse.Score{{Name: "human_relevance", Value: "pass"}}
	for name, tc := range map[string]struct {
		failPage int
		pages    int
		wantErr  error
	}{
		"three pages":           {0, 3, nil},
		"the second page fails": {2, 2, errPage},
	} {
		t.Run(name, func(t *testing.T) {
			lf := &pagedLangfuse{scores: [][]langfuse.Score{human, human, human}, failPage: tc.failPage}
			p := New(Config{Langfuse: lf, PageSize: 7})
			if err := p.refreshJudges(t.Context(), langfuse.Trace{ID: "t1"}); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			var want []langfuse.ScoresQuery
			for page := 1; page <= tc.pages; page++ {
				want = append(want, langfuse.ScoresQuery{TraceID: "t1", Page: page, Limit: 7})
			}
			if !slices.Equal(lf.scoreCalls, want) {
				t.Errorf("score calls = %+v, want %+v", lf.scoreCalls, want)
			}
		})
	}
}

func TestAPollReadsEveryTracePageWithinTheLookback(t *testing.T) {
	unlinked := [][]langfuse.Trace{{{ID: "t1"}, {ID: "t2"}}, {{ID: "t3"}}, {{ID: "t4"}}}
	for name, tc := range map[string]struct {
		lookback time.Duration
		pageSize int
		limit    int
		failPage int
		calls    int
		want     Stats
		wantErr  error
	}{
		"a lookback of 48 hours":              {48 * time.Hour, 2, 2, 0, 3, Stats{SkippedNoRequestID: 4}, nil},
		"no lookback reads the whole history": {0, 2, 2, 0, 3, Stats{SkippedNoRequestID: 4}, nil},
		"no page size reads 50 a page":        {0, 0, 50, 0, 3, Stats{SkippedNoRequestID: 4}, nil},
		"a failed page keeps earlier skips":   {0, 2, 2, 2, 2, Stats{SkippedNoRequestID: 2, PollErrors: 1}, errPage},
	} {
		t.Run(name, func(t *testing.T) {
			lf := &pagedLangfuse{traces: unlinked, failPage: tc.failPage}
			p := New(Config{Langfuse: lf, PageSize: tc.pageSize, Lookback: tc.lookback})
			before := time.Now()
			err := p.PollOnce(t.Context())
			after := time.Now()
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if got := p.Stats(); got != tc.want {
				t.Errorf("stats = %+v, want %+v", got, tc.want)
			}
			if len(lf.traceCalls) != tc.calls {
				t.Fatalf("trace calls = %+v, want %d", lf.traceCalls, tc.calls)
			}
			from := lf.traceCalls[0].From
			if tc.lookback == 0 && !from.IsZero() {
				t.Errorf("from = %v, want no lower bound", from)
			}
			if tc.lookback > 0 && (from.Before(before.Add(-tc.lookback)) || from.After(after.Add(-tc.lookback))) {
				t.Errorf("from = %v, want %v before the poll", from, tc.lookback)
			}
			for i, q := range lf.traceCalls {
				if want := (langfuse.TracesQuery{Tag: "assistant", From: from, Page: i + 1, Limit: tc.limit}); q != want {
					t.Errorf("trace call %d = %+v, want %+v", i, q, want)
				}
			}
		})
	}
}
