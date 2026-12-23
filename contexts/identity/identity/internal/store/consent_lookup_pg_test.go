package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func latest(t *testing.T, e regEnv, userID, purpose string) bool {
	t.Helper()
	got, err := e.users.LatestConsentGranted(context.Background(), userID, purpose)
	if err != nil {
		t.Fatalf("LatestConsentGranted(%s,%s): %v", userID, purpose, err)
	}
	return got
}

func TestLatestConsentGranted_Granted(t *testing.T) { // scenario: granted
	e := newRegEnv(t)
	seedConsentUser(t, e, "lc-granted")
	if err := e.users.AppendConsents(context.Background(), "lc-granted", []store.ConsentInput{{Purpose: "ANALYTICS", Granted: true, Version: "v1", Source: "banner"}}); err != nil {
		t.Fatal(err)
	}
	if !latest(t, e, "lc-granted", "ANALYTICS") {
		t.Fatal("granted = false, want true")
	}
}

func TestLatestConsentGranted_WithdrawnAfterGrant(t *testing.T) { // scenario: withdrawn
	e := newRegEnv(t)
	seedConsentUser(t, e, "lc-withdrawn")
	ctx := context.Background()
	if err := e.users.AppendConsents(ctx, "lc-withdrawn", []store.ConsentInput{{Purpose: "ANALYTICS", Granted: true, Version: "v1", Source: "banner"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE consents SET recorded_at = recorded_at - interval '1 hour' WHERE user_id='lc-withdrawn'`); err != nil {
		t.Fatal(err)
	}
	if err := e.users.AppendConsents(ctx, "lc-withdrawn", []store.ConsentInput{{Purpose: "ANALYTICS", Granted: false, Version: "v1", Source: "account"}}); err != nil {
		t.Fatal(err)
	}
	if latest(t, e, "lc-withdrawn", "ANALYTICS") {
		t.Fatal("granted = true, want false after withdrawal")
	}
}

func TestLatestConsentGranted_NoRecord(t *testing.T) { // scenario: no record
	e := newRegEnv(t)
	seedConsentUser(t, e, "lc-none")
	if err := e.users.AppendConsents(context.Background(), "lc-none", []store.ConsentInput{{Purpose: "MARKETING", Granted: true, Version: "v1", Source: "banner"}}); err != nil {
		t.Fatal(err)
	}
	if latest(t, e, "lc-none", "ANALYTICS") {
		t.Fatal("granted = true for a purpose never recorded")
	}
}

func TestLatestConsentGranted_OtherUsersRecordsIgnored(t *testing.T) { // scenario: no record
	e := newRegEnv(t)
	seedConsentUser(t, e, "lc-a")
	seedConsentUser(t, e, "lc-b")
	if err := e.users.AppendConsents(context.Background(), "lc-a", []store.ConsentInput{{Purpose: "ANALYTICS", Granted: true, Version: "v1", Source: "banner"}}); err != nil {
		t.Fatal(err)
	}
	if latest(t, e, "lc-b", "ANALYTICS") {
		t.Fatal("user b inherited user a's consent")
	}
}

func TestLatestConsentGranted_UnknownUser(t *testing.T) { // scenario: unknown or deleted
	e := newRegEnv(t)
	if latest(t, e, "lc-missing", "ANALYTICS") {
		t.Fatal("unknown user granted = true")
	}
}

func TestLatestConsentGranted_DeletedUserFalseEvenWithGrantedRow(t *testing.T) { // scenario: unknown or deleted
	e := newRegEnv(t)
	seedConsentUser(t, e, "lc-deleted")
	ctx := context.Background()
	if err := e.users.AppendConsents(ctx, "lc-deleted", []store.ConsentInput{{Purpose: "ANALYTICS", Granted: true, Version: "v1", Source: "banner"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE users SET status='deleted' WHERE id='lc-deleted'`); err != nil {
		t.Fatal(err)
	}
	if latest(t, e, "lc-deleted", "ANALYTICS") {
		t.Fatal("deleted user granted = true")
	}
}

func TestLatestConsentGranted_SameTimestampHighestIDWins(t *testing.T) { // scenario: Records with the same timestamp resolve by highest record id
	e := newRegEnv(t)
	seedConsentUser(t, e, "lc-tie")
	ctx := context.Background()
	if err := e.users.AppendConsents(ctx, "lc-tie", []store.ConsentInput{
		{Purpose: "ANALYTICS", Granted: true, Version: "v1", Source: "banner"},
		{Purpose: "ANALYTICS", Granted: false, Version: "v2", Source: "banner"},
	}); err != nil {
		t.Fatal(err)
	}
	var distinct int
	if err := e.pool.QueryRow(ctx, `SELECT count(DISTINCT recorded_at) FROM consents WHERE user_id='lc-tie'`).Scan(&distinct); err != nil {
		t.Fatal(err)
	}
	if distinct != 1 {
		t.Fatalf("precondition: distinct recorded_at = %d, want 1", distinct)
	}
	if latest(t, e, "lc-tie", "ANALYTICS") {
		t.Fatal("granted = true, want false (higher id is granted=false)")
	}
	if _, err := e.pool.Exec(ctx, `UPDATE consents SET granted = NOT granted WHERE user_id='lc-tie'`); err != nil {
		t.Fatal(err)
	}
	if !latest(t, e, "lc-tie", "ANALYTICS") {
		t.Fatal("granted = false after swapping, want true (higher id is now granted=true)")
	}
}
