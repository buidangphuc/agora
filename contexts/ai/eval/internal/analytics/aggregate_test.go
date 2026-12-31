package analytics

import (
	"maps"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

func TestOnlySeenImpressionsCountInTheArmRates(t *testing.T) {
	const day = "2026-12-01"
	first := snapshot{traceID: "t1", arm: "A", day: day}
	repeated := snapshot{traceID: "t1", arm: "A", day: day, repeat: true}
	armA := armDay{"A", day}
	pass, fail := map[string]label{"t1": {"u1", "pass"}}, map[string]label{"t1": {"u1", "fail"}}
	on := func(id string, actions ...string) []Event {
		var out []Event
		for _, a := range actions {
			out = append(out, Event{Action: code.EventAction(a), PrincipalID: "u1", ImpressionID: id})
		}
		return out
	}
	for name, tc := range map[string]struct {
		events []Event
		snaps  map[string]snapshot
		labels map[string]label
		counts map[armDay]armCounts
	}{
		"a click whose impression was lost": {
			on("r1", "card_click"), map[string]snapshot{"r1": first}, pass, nil,
		},
		"a click on a seen card": {
			on("r1", "impression", "card_click"), map[string]snapshot{"r1": first}, pass,
			map[armDay]armCounts{armA: {impressions: 1, clicks: 1}},
		},
		"repeated events": {
			on("r1", "impression", "card_click", "impression", "card_click"), map[string]snapshot{"r1": first}, pass,
			map[armDay]armCounts{armA: {impressions: 1, clicks: 1}},
		},
		"a click and a cart": {
			on("r1", "impression", "card_click", "add_to_cart"), map[string]snapshot{"r1": first}, pass,
			map[armDay]armCounts{armA: {impressions: 1, clicks: 1, carts: 1}},
		},
		"seen and asked again": {
			on("r1", "impression"), map[string]snapshot{"r1": repeated}, fail,
			map[armDay]armCounts{armA: {impressions: 1}},
		},
		"only seen": {
			on("r1", "impression"), map[string]snapshot{"r1": first}, nil,
			map[armDay]armCounts{armA: {impressions: 1}},
		},
		"clicked and asked again": {
			on("r1", "impression", "card_click"), map[string]snapshot{"r1": repeated}, pass,
			map[armDay]armCounts{armA: {impressions: 1, clicks: 1}},
		},
		"no impression id": {
			on("", "impression", "card_click"), map[string]snapshot{"": first}, nil, nil,
		},
		"an unknown action": {
			on("r1", "hover"), map[string]snapshot{"r1": first}, nil, nil,
		},
		"no arm": {
			on("r1", "impression", "card_click"), map[string]snapshot{"r1": {traceID: "t1", day: day}}, pass, nil,
		},
		"every arm and day on its own": {
			append(append(on("r1", "impression", "card_click"), on("r2", "impression")...), on("r3", "impression", "add_to_cart")...),
			map[string]snapshot{
				"r1": first,
				"r2": {traceID: "t2", arm: "A", day: "2026-12-02"},
				"r3": {traceID: "t3", arm: "B", day: day},
			},
			map[string]label{"t1": {"u1", "pass"}, "t3": {"u1", "pass"}},
			map[armDay]armCounts{
				armA:                {impressions: 1, clicks: 1},
				{"A", "2026-12-02"}: {impressions: 1},
				{"B", day}:          {impressions: 1, carts: 1},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(rt *rapid.T) {
				var replies []consentedReply
				for id, g := range groupByImpression(rapid.Permutation(tc.events).Draw(rt, "events")) {
					replies = append(replies, consentedReply{impression: g, snapshot: tc.snaps[id]})
				}
				if got := behaviourLabels(replies); !maps.Equal(got, tc.labels) {
					rt.Fatalf("labels = %v, want %v", got, tc.labels)
				}
				counts := map[armDay]armCounts{}
				for k, c := range countByArmDay(replies) {
					counts[k] = *c
				}
				if !maps.Equal(counts, tc.counts) {
					rt.Fatalf("counts = %v, want %v", counts, tc.counts)
				}
			})
		})
	}
}
