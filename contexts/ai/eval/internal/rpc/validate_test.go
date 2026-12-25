package rpc

import (
	"math"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func TestBatchParametersAreAcceptedExactlyInsideTheirLimits(t *testing.T) {
	type request = evalv1.CreateBatchRequest
	set := func(change func(*request)) *request {
		r := &request{Size: 10, Criterion: "relevance", Audience: evalv1.Audience_AUDIENCE_SYNTHETIC}
		change(r)
		return r
	}
	atMost := func(size int32) *request {
		return set(func(r *request) { r.Size, r.GoldRatio, r.RepeatRatio, r.DoubleRatio = size, 0.5, 0.5, 0.5 })
	}
	const badSize, badRatios = "size must be 1..500", "ratios must be 0..0.5"
	cases := map[string]struct {
		req  *request
		want string
	}{
		"smallest batch":   {atMost(1), ""},
		"largest batch":    {atMost(500), ""},
		"size 0":           {atMost(0), badSize},
		"size 501":         {atMost(501), badSize},
		"both audiences":   {set(func(r *request) { r.Audience = evalv1.Audience_AUDIENCE_BOTH }), ""},
		"no audience":      {set(func(r *request) { r.Audience = 0 }), "audience is required"},
		"unknown audience": {set(func(r *request) { r.Audience = 4 }), "audience is required"},
		"every feature":    {set(func(r *request) { r.Features = []string{"price", "stock", "returns", "cod", "general"} }), ""},
		"feature case":     {set(func(r *request) { r.Features = []string{"price", "Price"} }), "unknown feature"},
	}
	for value, ratio := range map[string]float64{
		"NaN": math.NaN(), "+Inf": math.Inf(1), "-Inf": math.Inf(-1),
		"just above": math.Nextafter(0.5, 1), "just below": -math.SmallestNonzeroFloat64,
	} {
		cases["gold ratio "+value] = struct {
			req  *request
			want string
		}{set(func(r *request) { r.GoldRatio = ratio }), badRatios}
		cases["repeat ratio "+value] = struct {
			req  *request
			want string
		}{set(func(r *request) { r.RepeatRatio = ratio }), badRatios}
		cases["double ratio "+value] = struct {
			req  *request
			want string
		}{set(func(r *request) { r.DoubleRatio = ratio }), badRatios}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := validate(tc.req)
			if tc.want == "" {
				if err != nil {
					t.Errorf("err = %v, want none", err)
				}
				return
			}
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tc.want {
				t.Errorf("err = %v, want InvalidArgument %q", err, tc.want)
			}
		})
	}
}

func TestARunIsValidOnlyWithPossibleCountsAndAToleranceFromZeroToOne(t *testing.T) {
	type result = evalv1.FeatureResult
	one := func(passed, total int32, tolerated float64) []*result {
		return []*result{{Feature: "price", Passed: passed, Total: total, ToleratedFailureRate: tolerated}}
	}
	for name, tc := range map[string]struct {
		results []*result
		want    bool
	}{
		"tolerates nothing":             {one(18, 20, 0), true},
		"tolerates everything":          {one(18, 20, 1), true},
		"tolerance just above 1":        {one(18, 20, math.Nextafter(1, 2)), false},
		"tolerance just below 0":        {one(18, 20, -math.SmallestNonzeroFloat64), false},
		"tolerance is no number":        {one(18, 20, math.NaN()), false},
		"tolerance is infinite":         {one(18, 20, math.Inf(1)), false},
		"every case passed":             {one(20, 20, 0.1), true},
		"one more passed than ran":      {one(21, 20, 0.1), false},
		"no case ran":                   {one(0, 0, 0.1), true},
		"no results":                    {nil, true},
		"a bad result after a good one": {append(one(18, 20, 0.1), one(2, 1, 0.1)...), false},
	} {
		if got := validRun(&evalv1.RecordEvalRunRequest{RunId: "r1", CommitSha: "abc", Results: tc.results}); got != tc.want {
			t.Errorf("%s: valid = %v, want %v", name, got, tc.want)
		}
	}
}
