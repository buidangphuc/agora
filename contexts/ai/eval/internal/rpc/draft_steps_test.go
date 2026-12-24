package rpc

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sampling"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

type textOf func(id string) (langfuse.Trace, error)

func (f textOf) GetTrace(_ context.Context, id string) (langfuse.Trace, error) { return f(id) }

func readable(id string) (langfuse.Trace, error) {
	return langfuse.Trace{ID: id, Question: "q " + id, Answer: "a " + id, Cards: []byte(id), Context: "c " + id}, nil
}

func hasTextOf(it store.NewItem, id string) bool {
	return it.TraceID == id && it.Question == "q "+id && it.Answer == "a "+id && string(it.Cards) == id && it.Context == "c "+id
}

func TestDoublesAreUnusedSyntheticTracesOfTheRequestedFeatures(t *testing.T) {
	synthetic := func(id, feature string) sampling.Candidate {
		return sampling.Candidate{TraceID: id, Feature: feature, Synthetic: true}
	}
	pool := []sampling.Candidate{
		synthetic("p1", "price"), synthetic("s1", "stock"), synthetic("p2", "price"),
		synthetic("s2", "stock"), synthetic("p3", "price"), {TraceID: "real", Feature: "price"},
	}
	for name, tc := range map[string]struct {
		features []string
		audience sampling.Audience
		drawn    string
		want     []string
	}{
		"the requested feature only":    {[]string{"price"}, sampling.AudienceSynthetic, "", []string{"p1", "p2", "p3"}},
		"no feature means every one":    {nil, sampling.AudienceSynthetic, "", []string{"p1", "p2", "p3", "s1", "s2"}},
		"never a trace of the batch":    {[]string{"price"}, sampling.AudienceSynthetic, "p2", []string{"p1", "p3"}},
		"never a real trace":            {[]string{"price"}, sampling.AudienceBoth, "", []string{"p1", "p2", "p3"}},
		"none for a real-only audience": {[]string{"price"}, sampling.AudienceReal, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			d := &batchDraft{
				req:  &evalv1.CreateBatchRequest{Size: 10, DoubleRatio: 0.5, Features: tc.features},
				pool: pool, audience: tc.audience,
				hmacOf: map[string]string{"p1": "owner-p1"},
			}
			if tc.drawn != "" {
				d.items = []store.NewItem{{TraceID: tc.drawn, Synthetic: true}}
			}
			drawn := len(d.items)
			s := &AdminService{lf: textOf(readable)}
			if tc.audience == sampling.AudienceReal {
				s.lf = nil
			}
			if err := s.addDoubles(t.Context(), d); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, it := range d.items[drawn:] {
				got = append(got, it.TraceID)
				if it.Kind != "double" || !it.Synthetic || it.UserHMAC != d.hmacOf[it.TraceID] || !hasTextOf(it, it.TraceID) {
					t.Errorf("double = %+v", it)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("doubles = %v, want %v", got, tc.want)
			}
		})
	}
}

func wantedItems(n int) []store.NewItem {
	out := make([]store.NewItem, n)
	for i := range out {
		out[i].TraceID = fmt.Sprintf("t%d", i)
	}
	return out
}

func TestEveryItemGetsTheTextOfItsOwnTrace(t *testing.T) {
	wanted := wantedItems(20)
	got, err := (&AdminService{lf: textOf(readable)}).withText(t.Context(), wanted)
	if err != nil || len(got) != len(wanted) {
		t.Fatalf("got %d items, %v, want %d", len(got), err, len(wanted))
	}
	for i, it := range got {
		if !hasTextOf(it, wanted[i].TraceID) {
			t.Errorf("item %d = %+v, want the text of %s", i, it, wanted[i].TraceID)
		}
	}
}

func TestAFailedTraceFailsTheStepWithoutAPartialResult(t *testing.T) {
	refused := errors.New("connection refused")
	s := &AdminService{lf: textOf(func(id string) (langfuse.Trace, error) {
		if id == "t1" || id == "t3" {
			return langfuse.Trace{}, refused
		}
		return readable(id)
	})}
	got, err := s.withText(t.Context(), wantedItems(5))
	if got != nil || !errors.Is(err, refused) || !strings.HasPrefix(err.Error(), "2 of 5 traces not read, first: trace t1: ") {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestOnlyABatchThatNeedsTextNeedsATraceReader(t *testing.T) {
	s := &AdminService{}
	if got, err := s.withText(t.Context(), nil); err != nil || len(got) != 0 {
		t.Errorf("without items: %v, %v", got, err)
	}
	if _, err := s.withText(t.Context(), wantedItems(1)); err == nil {
		t.Error("with an item: want an error")
	}
}
