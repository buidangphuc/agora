package reliability_test

import (
	"math"
	"testing"

	"github.com/buidangphuc/team-eval/internal/reliability"
)

func rep(v string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func table(pp, pf, fp, ff int) (a, b []string) {
	for _, c := range []struct {
		x, y string
		n    int
	}{{"pass", "pass", pp}, {"pass", "fail", pf}, {"fail", "pass", fp}, {"fail", "fail", ff}} {
		a = append(a, rep(c.x, c.n)...)
		b = append(b, rep(c.y, c.n)...)
	}
	return
}

func TestCohenKappa_EC09(t *testing.T) {
	a, b := table(8, 2, 2, 8)
	k, ok := reliability.CohenKappa(a, b)
	if !ok {
		t.Fatal("kappa unset for a defined 2x2 table")
	}
	if math.Abs(k-0.6) > 1e-9 {
		t.Fatalf("kappa = %v, want 0.6", k)
	}
	k2, ok := reliability.CohenKappa(b, a)
	if !ok || math.Abs(k2-0.6) > 1e-9 {
		t.Fatalf("kappa is not symmetric: %v %v", k2, ok)
	}
}

func TestCohenKappaPerfectAndOpposite_EC09(t *testing.T) {
	a, b := table(5, 0, 0, 5)
	if k, ok := reliability.CohenKappa(a, b); !ok || math.Abs(k-1) > 1e-9 {
		t.Fatalf("perfect agreement kappa = %v ok=%v, want 1", k, ok)
	}
	a, b = table(0, 5, 5, 0)
	if k, ok := reliability.CohenKappa(a, b); !ok || math.Abs(k+1) > 1e-9 {
		t.Fatalf("total disagreement kappa = %v ok=%v, want -1", k, ok)
	}
}

func TestKappaUndefined_EC10(t *testing.T) {
	cases := map[string][2][]string{
		"both only pass":     {rep("pass", 20), rep("pass", 20)},
		"both only fail":     {rep("fail", 20), rep("fail", 20)},
		"four shared items":  {{"pass", "fail", "pass", "fail"}, {"pass", "fail", "fail", "pass"}},
		"no shared items":    {nil, nil},
		"one rater constant": {rep("pass", 10), append(rep("pass", 5), rep("fail", 5)...)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			k, ok := reliability.CohenKappa(c[0], c[1])
			if ok {
				t.Fatalf("kappa = %v, want unset", k)
			}
		})
	}
}

func TestKappaFiveSharedItemsIsDefined_EC10(t *testing.T) {
	a := []string{"pass", "fail", "pass", "fail", "pass"}
	b := []string{"pass", "fail", "pass", "fail", "fail"}
	k, ok := reliability.CohenKappa(a, b)
	if !ok || math.IsNaN(k) {
		t.Fatalf("five shared items with both verdicts: kappa=%v ok=%v, want defined", k, ok)
	}
}

func TestKappaOneConstantRaterIsZero_EC10(t *testing.T) {
	a := rep("pass", 10)
	b := append(rep("pass", 5), rep("fail", 5)...)
	k, ok := reliability.CohenKappa(a, b)
	if !ok || math.Abs(k) > 1e-9 {
		t.Fatalf("kappa = %v ok=%v, want defined 0", k, ok)
	}
}
