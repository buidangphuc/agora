package duckdb

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"testing"
)

func TestGA4EventsViewUsesTheSharedEventNames(t *testing.T) {
	raw, err := os.ReadFile("../../../../../../contracts/testdata/ga4-event-names.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}

	w, err := Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for eventType := range want {
		if _, err := w.DB().Exec("INSERT INTO tracking_events (event_id, event_type, occurred_at) VALUES (?, ?, TIMESTAMP '2026-10-01')", eventType, eventType); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := w.DB().Query("SELECT event_id, event_name FROM ga4_events")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var eventType, name string
		if err := rows.Scan(&eventType, &name); err != nil {
			t.Fatal(err)
		}
		got[eventType] = name
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, want) {
		t.Fatalf("ga4_events names = %v, want %v", got, want)
	}
}
