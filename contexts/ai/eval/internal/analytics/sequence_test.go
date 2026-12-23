package analytics_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/analytics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sqltape"
)

type tapedSource struct {
	tape   *sqltape.Tape
	events []analytics.Event
	err    error
}

func (s *tapedSource) Events(context.Context) ([]analytics.Event, error) {
	s.tape.Note("read events")
	return s.events, s.err
}

type tapedConsent struct {
	tape   *sqltape.Tape
	denied string
	failAt int
	asked  []string
}

func (c *tapedConsent) GetUserConsent(_ context.Context, userID string) (bool, error) {
	c.tape.Note("check consent")
	c.asked = append(c.asked, userID)
	if len(c.asked) == c.failAt {
		return false, errors.New("identity unavailable")
	}
	return userID != c.denied, nil
}

var (
	readCalls = []string{
		"read events",
		"SELECT s.request_id, s.trace_id, COALESCE(s.arm, ''), (s.tra",
	}
	consentCalls = []string{"check consent", "check consent"}
	storeCalls   = []string{
		"begin",
		"INSERT INTO eval_labels (labeler_id, trace_id, criterion, ve",
		"INSERT INTO eval_labels (labeler_id, trace_id, criterion, ve",
		"INSERT INTO eval_ab_daily (arm, day, replies, errors, p95_la",
		"UPDATE eval_ab_daily SET consented_impressions = $3, card_cl",
		"commit",
	}
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func TestPullCallSequence(t *testing.T) {
	base := newDB(t)
	for _, id := range []string{"click", "cart", "seen", "denied-1", "denied-2"} {
		seed(t, base, trace{id: id, user: "h-" + id, arm: "A"})
	}
	pool, tape := sqltape.Pool(t, base)
	src := &tapedSource{tape: tape, events: []analytics.Event{
		ev("impression", "u1", "req-click"), ev("card_click", "u1", "req-click"),
		ev("impression", "u1", "req-cart"), ev("add_to_cart", "u1", "req-cart"),
		ev("impression", "u1", "req-seen"),
		ev("card_click", "u2", "req-denied-1"), ev("card_click", "u2", "req-denied-2"),
		ev("card_click", "u3", "req-without-snapshot"), ev("card_click", "u4", ""),
	}}
	consent := &tapedConsent{tape: tape, denied: "u2"}
	p := puller(pool, consent, src)
	reset := func(failSQL, failConsent int) {
		tape.Reset(failSQL)
		consent.asked, consent.failAt = nil, failConsent
	}
	stored := func() int {
		return behaviourCount(t, base) + count(t, base, `SELECT count(*) FROM eval_ab_daily`)
	}
	logs := captureLogs(t)
	expectFailure := func(what, step string, dropped uint64, want []string) {
		t.Helper()
		before := p.Stats()
		logs.Reset()
		pull(t, p)
		if got := logs.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "pull step "+step+":") {
			t.Errorf("%s: log = %q, want one line naming step %s", what, got, step)
		}
		after := p.Stats()
		if after.Errors != before.Errors+1 {
			t.Errorf("%s: errors rose by %d, want 1", what, after.Errors-before.Errors)
		}
		if got := after.DroppedNoConsent - before.DroppedNoConsent; got != dropped {
			t.Errorf("%s: dropped rose by %d, want %d", what, got, dropped)
		}
		if got := tape.Calls(); !slices.Equal(got, want) {
			t.Errorf("%s: calls =\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if n := stored(); n != 0 {
			t.Fatalf("%s: %d rows stored, want 0", what, n)
		}
	}

	reset(0, 0)
	src.err = errors.New("export unreadable")
	expectFailure("events", "read_events", 0, readCalls[:1])
	src.err = nil

	reset(1, 0)
	expectFailure("snapshots", "load_snapshots", 0, readCalls)

	reset(0, 1)
	expectFailure("consent", "check_consent", 0, slices.Concat(readCalls, consentCalls[:1]))

	for i, statement := range storeCalls {
		reset(i+2, 0)
		want := slices.Concat(readCalls, consentCalls, storeCalls[:i+1])
		if statement != "begin" && statement != "commit" {
			want = append(want, "rollback")
		}
		expectFailure(statement, "store", 2, want)
	}

	reset(0, 0)
	before := p.Stats()
	pull(t, p)
	if got := p.Stats(); got.Errors != before.Errors || got.DroppedNoConsent != before.DroppedNoConsent+2 {
		t.Errorf("stats = %+v after %+v, want 2 more rows dropped and no error", got, before)
	}
	if got, want := tape.Calls(), slices.Concat(readCalls, consentCalls, storeCalls); !slices.Equal(got, want) {
		t.Errorf("calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	slices.Sort(consent.asked)
	if !slices.Equal(consent.asked, []string{"u1", "u2"}) {
		t.Errorf("consent asked for %v, want u1 and u2 once each", consent.asked)
	}
	if got := behaviourLabels(t, base); len(got) != 2 || got["click"] != "pass" || got["cart"] != "pass" {
		t.Errorf("labels = %v, want click and cart pass", got)
	}
	if n := count(t, base, `SELECT count(*) FROM eval_labels WHERE source = 'behaviour' AND labeler_id = 'u1'`); n != 2 {
		t.Errorf("labels attributed to u1 = %d, want 2", n)
	}
	if n := count(t, base, `SELECT count(*) FROM eval_ab_daily WHERE arm = 'A' AND replies = 5 AND consented_impressions = 3 AND card_clicks = 1 AND add_to_carts = 1`); n != 1 {
		t.Errorf("daily row with the consented counts = %d, want 1", n)
	}
}
