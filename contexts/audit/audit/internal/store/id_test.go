package store_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/audit"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/store"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/store/storetest"
)

var fullUUIDEventID = regexp.MustCompile(`^audit_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func TestNewEventIDIsFullUUID(t *testing.T) {
	id := store.NewEventID()
	if !fullUUIDEventID.MatchString(id) {
		t.Fatalf("id %q is not audit_ plus a full uuid", id)
	}
	if len(id) != 42 {
		t.Fatalf("id length = %d, want 42", len(id))
	}
	mem := storetest.NewMemory()
	ev, err := mem.Append(context.Background(), audit.Event{ActorID: "a", Action: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !fullUUIDEventID.MatchString(ev.ID) {
		t.Fatalf("memory store id %q is not audit_ plus a full uuid", ev.ID)
	}
}

func TestNewEventIDHundredThousandDistinct(t *testing.T) {
	const n = 100000
	seen := make(map[string]struct{}, n)
	for range n {
		seen[store.NewEventID()] = struct{}{}
	}
	if len(seen) != n {
		t.Fatalf("distinct ids = %d, want %d", len(seen), n)
	}
}

func TestLegacyShortIDRowStillListed(t *testing.T) {
	mem := storetest.NewMemory()
	ctx := context.Background()
	if _, err := mem.Append(ctx, audit.Event{ID: "audit_1a2b3c4d", ActorID: "a", Action: "x"}); err != nil {
		t.Fatal(err)
	}
	got, total, err := mem.Query(ctx, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != "audit_1a2b3c4d" {
		t.Fatalf("got %+v total %d, want the legacy row unchanged", got, total)
	}
}
