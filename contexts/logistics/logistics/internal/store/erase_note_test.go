package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestErasingAnAccountEmptiesTheNotesOfItsParcels(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	asBuyer, asSeller, other := create(t, s), create(t, s), create(t, s)
	for _, code := range []string{asBuyer.Code, asSeller.Code, other.Code} {
		if _, err := pool.Exec(ctx, `INSERT INTO parcel_events (event_id, parcel_code, version, state, reason, note, actor_id, request_key, created_at)
			SELECT $1, code, version + 100, state, '', 'called the customer', 'staff', $1, now() FROM parcels WHERE code = $2`, uuid.NewString(), code); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Erase(ctx, uuid.NewString(), asBuyer.BuyerID); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, uuid.NewString(), asSeller.SellerID); err != nil {
		t.Fatal(err)
	}
	count := func(code, note string) int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM parcel_events WHERE parcel_code = $1 AND note = $2 AND actor_id = 'staff'`, code, note).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, code := range []string{asBuyer.Code, asSeller.Code} {
		if count(code, "called the customer") != 0 || count(code, "") != 1 {
			t.Errorf("parcel %s keeps a note, or lost its actor", code)
		}
	}
	if count(other.Code, "called the customer") != 1 {
		t.Error("the note of another parcel changed")
	}
}
