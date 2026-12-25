package reconcile_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

func TestTheCommandChecksAnyPeriod(t *testing.T) {
	f := newFixture(t)
	j := f.job()
	f.diffs = []reconcile.Difference{diff("a", "o1")}
	var out bytes.Buffer
	if err := reconcile.Command(t.Context(), j, []string{"-from", "2026-01-05", "-to", "2026-01-06"}, &out); err != nil {
		t.Fatal(err)
	}
	want := reconcile.Period{
		From: time.Date(2026, 1, 4, 17, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 1, 6, 17, 0, 0, 0, time.UTC),
	}
	if !f.asked.From.Equal(want.From) || !f.asked.To.Equal(want.To) {
		t.Errorf("period = %v, want %v", f.asked, want)
	}
	for _, part := range []string{"a", "o1", "ours", "theirs", "1 difference"} {
		if !strings.Contains(out.String(), part) {
			t.Errorf("output %q lacks %q", out.String(), part)
		}
	}
	f.tick(j, 0)
	if n := f.calls.Load(); n != 2 {
		t.Errorf("%d checks, want 2: the command does not replace the nightly run", n)
	}
	for _, args := range [][]string{
		{},
		{"-from", "2026-01-05"},
		{"-from", "05/01/2026", "-to", "2026-01-06"},
		{"-from", "2026-01-06", "-to", "2026-01-05"},
		{"-from", "2026-01-05", "-to", "2026-01-06", "extra"},
	} {
		if err := reconcile.Command(t.Context(), j, args, &out); err == nil {
			t.Errorf("args %v accepted", args)
		}
	}
	if n := f.calls.Load(); n != 2 {
		t.Errorf("a refused command ran the check")
	}
}
