package docs

import (
	"os"
	"strings"
	"testing"
)

func rowContaining(t *testing.T, prefix string) string {
	t.Helper()
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	t.Fatalf("no README row starting with %q", prefix)
	return ""
}

// task 3: README Consume row for engagement.events lists ReviewHidden / review_hidden.
func TestTask3_ReadmeConsumeRowListsReviewHidden(t *testing.T) {
	row := rowContaining(t, "| Consume | `engagement.events`")
	for _, want := range []string{"ReviewHidden", "review_hidden", "ReviewUnhidden", "review_unhidden"} {
		if !strings.Contains(row, want) {
			t.Errorf("Consume row missing %q", want)
		}
	}
}

// task 3: engagement_facts row lists review_id column.
func TestTask3_ReadmeEngagementFactsRowListsReviewID(t *testing.T) {
	row := rowContaining(t, "| `engagement_facts`")
	if !strings.Contains(row, "review_id") {
		t.Errorf("engagement_facts row missing review_id")
	}
}

func TestReadmeStatesRetentionAndDeadLetterRules(t *testing.T) {
	if row := rowContaining(t, "| Produce | `analytics.events.dlq`"); !strings.Contains(row, "listing.events.analytics.dlq") || !strings.Contains(row, "7 days") {
		t.Errorf("dead-letter row does not name the listing topic and the 7 days: %s", row)
	}
	if row := rowContaining(t, "| `ga4_relay_erased`"); !strings.Contains(row, "ERASURE_TOMBSTONE_SECRET") {
		t.Errorf("ga4_relay_erased row does not name its secret: %s", row)
	}
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if strings.Contains(text, "there is no dead-letter topic for them") {
		t.Error("README still says that undecodable records have no dead-letter topic")
	}
	if !strings.Contains(text, "until the relay reads the next denied event") {
		t.Error("README does not state the accepted lag of the relay after a withdrawal")
	}
}
