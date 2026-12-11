package analytics_test

import (
	"testing"
	"time"
)

func TestBehaviourYieldsWeakLabels_ER16(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "t1", user: "h-u1", arm: "A"})
	seed(t, pool, trace{id: "t2", user: "h-u2", arm: "A"})
	seed(t, pool, trace{id: "t3", user: "h-u3", arm: "A", qhash: "same"})
	seed(t, pool, trace{id: "t3b", user: "h-u3", arm: "A", qhash: "same", ts: baseTS.Add(10 * time.Minute)})
	src := &fakeSource{}
	src.set(
		ev("impression", "u1", "req-t1"), ev("card_click", "u1", "req-t1"),
		ev("impression", "u2", "req-t2"), ev("add_to_cart", "u2", "req-t2"),
		ev("impression", "u3", "req-t3"),
	)
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	got := behaviourLabels(t, pool)
	want := map[string]string{"t1": "pass", "t2": "pass", "t3": "fail"}
	if len(got) != len(want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("label[%s] = %q, want %q", k, got[k], v)
		}
	}
	var labeler string
	if err := pool.QueryRow(t.Context(), `SELECT labeler_id FROM eval_labels WHERE source = 'behaviour' AND trace_id = 't1'`).Scan(&labeler); err != nil {
		t.Fatal(err)
	}
	if labeler != "u1" {
		t.Errorf("labeler_id = %q, want identity user id u1", labeler)
	}
}

func TestRepeatWindowBoundary(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "a0", user: "h-a", qhash: "qa", ts: baseTS})
	seed(t, pool, trace{id: "a1", user: "h-a", qhash: "qa", ts: baseTS.Add(30 * time.Minute)})
	seed(t, pool, trace{id: "b0", user: "h-b", qhash: "qb", ts: baseTS})
	seed(t, pool, trace{id: "b1", user: "h-b", qhash: "qb", ts: baseTS.Add(31 * time.Minute)})
	src := &fakeSource{}
	src.set(ev("impression", "a", "req-a0"), ev("impression", "b", "req-b0"))
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	got := behaviourLabels(t, pool)
	if len(got) != 1 || got["a0"] != "fail" {
		t.Errorf("labels = %v, want only a0=fail (ER-31)", got)
	}
}

func TestRepeatNeedsSameHashAndUser(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "x0", user: "h-x", qhash: "q1", ts: baseTS})
	seed(t, pool, trace{id: "x1", user: "h-x", qhash: "q2", ts: baseTS.Add(5 * time.Minute)})
	seed(t, pool, trace{id: "y1", user: "h-y", qhash: "q1", ts: baseTS.Add(6 * time.Minute)})
	src := &fakeSource{}
	src.set(ev("impression", "x", "req-x0"))
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	if got := behaviourLabels(t, pool); len(got) != 0 {
		t.Errorf("labels = %v, want none (ER-32)", got)
	}
}

func TestRepeatBeforeEarlierReplyIsNotARepeat_ER31(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "late", user: "h-a", qhash: "qa", ts: baseTS.Add(5 * time.Minute)})
	seed(t, pool, trace{id: "early", user: "h-a", qhash: "qa", ts: baseTS})
	src := &fakeSource{}
	src.set(ev("impression", "a", "req-late"))
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	if got := behaviourLabels(t, pool); len(got) != 0 {
		t.Errorf("labels = %v, want none: the later reply has no later repeat", got)
	}
}

func TestClickBeatsRepeat(t *testing.T) {
	for _, action := range []string{"card_click", "add_to_cart"} {
		t.Run(action, func(t *testing.T) {
			pool := newDB(t)
			seed(t, pool, trace{id: "c0", user: "h-c", qhash: "qc", ts: baseTS})
			seed(t, pool, trace{id: "c1", user: "h-c", qhash: "qc", ts: baseTS.Add(10 * time.Minute)})
			src := &fakeSource{}
			src.set(ev("impression", "c", "req-c0"), ev(action, "c", "req-c0"))
			pull(t, puller(pool, &fakeConsent{all: true}, src))
			got := behaviourLabels(t, pool)
			if len(got) != 1 || got["c0"] != "pass" {
				t.Errorf("labels = %v, want exactly c0=pass (ER-33)", got)
			}
			if n := behaviourCount(t, pool); n != 1 {
				t.Errorf("behaviour rows = %d, want 1", n)
			}
		})
	}
}

func TestUnconsentedRowsDropped_ER17(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "n1", user: "h-n", arm: "A"})
	src := &fakeSource{}
	src.set(ev("card_click", "nouser", "req-n1"))
	p := puller(pool, &fakeConsent{granted: map[string]bool{}}, src)
	pull(t, p)
	if n := behaviourCount(t, pool); n != 0 {
		t.Errorf("behaviour labels = %d, want 0", n)
	}
	if got := p.Stats().DroppedNoConsent; got != 1 {
		t.Errorf("dropped no_consent = %d, want 1", got)
	}
}
