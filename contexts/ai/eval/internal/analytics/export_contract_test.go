package analytics_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/analytics"
)

func TestTheFileThatAnalyticsExportsYieldsTheCardClicks(t *testing.T) {
	exported, err := os.ReadFile("../../../../analytics/analytics/internal/export/testdata/assistant_cards.parquet")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, exportFile), exported, 0o600); err != nil {
		t.Fatal(err)
	}
	pool := newDB(t)
	for _, reply := range []string{"reply-clicked", "reply-seen", "reply-other-list"} {
		seed(t, pool, trace{id: reply, request: reply, user: "h-buyer", arm: "A"})
	}
	p := analytics.New(analytics.Config{Pool: pool, Consent: &fakeConsent{granted: map[string]bool{"buyer-1": true}}, Dir: dir})
	pull(t, p)

	if got := p.Stats(); got.Errors != 0 || got.DroppedNoConsent != 0 {
		t.Fatalf("stats = %+v, want no error and no dropped row", got)
	}
	if got := behaviourLabels(t, pool); len(got) != 1 || got["reply-clicked"] != "pass" {
		t.Errorf("labels = %v, want only reply-clicked = pass", got)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_ab_daily WHERE arm = 'A' AND consented_impressions = 3 AND card_clicks = 1 AND add_to_carts = 0`); n != 1 {
		t.Errorf("daily rows with 3 impressions, 1 click and 0 carts = %d, want 1", n)
	}
}
