package store

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
)

func gold(labeler, item string, verdict, expected code.Verdict) answer {
	return answer{labeler: labeler, kind: "gold", item: item, verdict: verdict, expected: expected, hasExpected: expected != ""}
}

func given(labeler string, kind code.ItemKind, item string, verdict code.Verdict) answer {
	return answer{labeler: labeler, kind: kind, item: item, verdict: verdict}
}

func TestReliabilityCountsOnlyTheLabelersOwnValidPairs(t *testing.T) {
	for name, tc := range map[string]struct {
		answers []answer
		want    []LabelerReliability
	}{
		"gold without an expected verdict is not counted": {
			[]answer{gold("a", "g1", "pass", "")},
			[]LabelerReliability{{LabelerID: "a"}},
		},
		"gold is correct only when it equals the expected verdict": {
			[]answer{gold("a", "g1", "pass", "pass"), gold("a", "g2", "fail", "pass")},
			[]LabelerReliability{{"a", reliability.Metrics{GoldAnswers: 2, GoldCorrect: 1}}},
		},
		"a repeat pairs with the ordinary answer of the same labeler": {
			[]answer{
				given("a", "ordinary", "i1", "pass"), given("b", "ordinary", "i1", "fail"),
				given("a", "repeat", "i1", "pass"), given("b", "repeat", "i1", "pass"),
			},
			[]LabelerReliability{
				{"a", reliability.Metrics{RepeatPairs: 1, RepeatEqual: 1}},
				{"b", reliability.Metrics{RepeatPairs: 1}},
			},
		},
		"a repeat without an own ordinary answer is no pair": {
			[]answer{given("b", "ordinary", "i1", "pass"), given("a", "repeat", "i1", "pass")},
			[]LabelerReliability{{LabelerID: "a"}, {LabelerID: "b"}},
		},
		"a double nobody else answered has no kappa": {
			[]answer{given("a", "double", "d1", "pass")},
			[]LabelerReliability{{"a", reliability.Metrics{SharedDoubles: 1}}},
		},
		"labelers are sorted": {
			[]answer{gold("z", "g1", "pass", ""), gold("a", "g1", "pass", ""), gold("m", "g1", "pass", "")},
			[]LabelerReliability{{LabelerID: "a"}, {LabelerID: "m"}, {LabelerID: "z"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(rt *rapid.T) {
				rows := rapid.Permutation(tc.answers).Draw(rt, "rows")
				if got := computeReliability(rows); !reflect.DeepEqual(got, tc.want) {
					rt.Fatalf("reliability = %+v, want %+v", got, tc.want)
				}
			})
		})
	}
}
