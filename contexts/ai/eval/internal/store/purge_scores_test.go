package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

type pagedScores struct {
	langfuse.API
	pages     [][]langfuse.Score
	failPage  int
	failID    string
	listed    []langfuse.ScoresQuery
	requested []string
}

var errScores = errors.New("langfuse unavailable")

func (p *pagedScores) ListScores(_ context.Context, q langfuse.ScoresQuery) (langfuse.ScorePage, error) {
	p.listed = append(p.listed, q)
	if q.Page == p.failPage {
		return langfuse.ScorePage{}, errScores
	}
	out := langfuse.ScorePage{TotalPages: len(p.pages)}
	if q.Page <= len(p.pages) {
		out.Scores = p.pages[q.Page-1]
	}
	return out, nil
}

func (p *pagedScores) DeleteScore(_ context.Context, id string) error {
	p.requested = append(p.requested, id)
	if id == p.failID {
		return errScores
	}
	return nil
}

func TestPurgeDeletesTheHumanScoresOfEveryPageAndReportsFailure(t *testing.T) {
	h1 := langfuse.Score{ID: "h1", Name: "human_relevance"}
	h2 := langfuse.Score{ID: "h2", Name: "human_tone"}
	judge := langfuse.Score{ID: "j1", Name: "relevance"}
	humanity := langfuse.Score{ID: "j2", Name: "humanity"}
	for name, tc := range map[string]struct {
		api       pagedScores
		listCalls int
		requested []string
		wantErr   error
	}{
		"human scores on two pages":         {pagedScores{pages: [][]langfuse.Score{{h1, judge}, {h2}}}, 2, []string{"h1", "h2"}, nil},
		"judge scores stay":                 {pagedScores{pages: [][]langfuse.Score{{judge, humanity}}}, 1, nil, nil},
		"a page that fails deletes nothing": {pagedScores{pages: [][]langfuse.Score{{h1}, {h2}}, failPage: 2}, 2, nil, errScores},
		"a failed delete is reported":       {pagedScores{pages: [][]langfuse.Score{{h1, h2}}, failID: "h1"}, 1, []string{"h1"}, errScores},
		"a trace without scores":            {pagedScores{}, 1, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			api := tc.api
			if err := purgeTraceScores(t.Context(), &api, "trace-1"); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if !slices.Equal(api.requested, tc.requested) {
				t.Errorf("deletes = %v, want %v", api.requested, tc.requested)
			}
			var want []langfuse.ScoresQuery
			for page := 1; page <= tc.listCalls; page++ {
				want = append(want, langfuse.ScoresQuery{TraceID: "trace-1", Page: page, Limit: 100})
			}
			if !slices.Equal(api.listed, want) {
				t.Errorf("listed = %+v, want %+v", api.listed, want)
			}
		})
	}
}
