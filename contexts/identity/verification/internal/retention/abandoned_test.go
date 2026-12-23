package retention_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
)

func seedGrant(t *testing.T, pool *pgxpool.Pool, objs *objects.Fake, key string, expiredAgo time.Duration, used, withObject bool) {
	t.Helper()
	expires := now.Add(-expiredAgo)
	var usedAt *time.Time
	if used {
		v := expires.Add(-time.Minute)
		usedAt = &v
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO kyc_upload_grants (object_key, user_id, content_type, size_bytes, issued_at, expires_at, used_at)
		VALUES ($1, 'u-1', 'image/jpeg', 100, $2, $3, $4)`, key, expires.Add(-15*time.Minute), expires, usedAt); err != nil {
		t.Fatalf("seed grant: %v", err)
	}
	if withObject {
		objs.Put(key, "image/jpeg", 100)
	}
}

func grantExists(t *testing.T, pool *pgxpool.Pool, key string) bool {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM kyc_upload_grants WHERE object_key=$1`, key).Scan(&n); err != nil {
		t.Fatalf("count grant: %v", err)
	}
	return n > 0
}

func TestSweepsAbandonedGrantAndObject(t *testing.T) {
	pool := migratedPool(t)
	objs := objects.NewFake()
	seedGrant(t, pool, objs, "kyc/u-1/a", 2*time.Hour+15*time.Minute, false, true)

	if _, err := newSweeper(pool, objs).SweepOnce(context.Background(), now); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if objs.Has("kyc/u-1/a") {
		t.Error("object still exists after sweep")
	}
	if grantExists(t, pool, "kyc/u-1/a") {
		t.Error("grant row still exists after sweep")
	}
}

func TestAbandonedGrantInsideMarginKept(t *testing.T) {
	pool := migratedPool(t)
	objs := objects.NewFake()
	seedGrant(t, pool, objs, "kyc/u-1/a", 59*time.Minute, false, true)
	seedGrant(t, pool, objs, "kyc/u-1/b", time.Hour, false, true)

	if _, err := newSweeper(pool, objs).SweepOnce(context.Background(), now); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	for _, k := range []string{"kyc/u-1/a", "kyc/u-1/b"} {
		if !objs.Has(k) || !grantExists(t, pool, k) {
			t.Errorf("grant %s or its object was removed inside the margin", k)
		}
	}
}

func TestUsedGrantNeverSwept(t *testing.T) {
	pool := migratedPool(t)
	objs := objects.NewFake()
	seedGrant(t, pool, objs, "kyc/u-1/a", 2*day, true, true)

	if _, err := newSweeper(pool, objs).SweepOnce(context.Background(), now); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if !objs.Has("kyc/u-1/a") || !grantExists(t, pool, "kyc/u-1/a") {
		t.Fatal("used grant or its object was swept")
	}
}

func TestAbandonedGrantRetriedAfterStorageFailure(t *testing.T) {
	pool := migratedPool(t)
	objs := objects.NewFake()
	seedGrant(t, pool, objs, "kyc/u-1/a", 3*time.Hour, false, true)
	sw := newSweeper(pool, objs)

	objs.SetError(errors.New("storage down"))
	if _, err := sw.SweepOnce(context.Background(), now); err == nil {
		t.Fatal("SweepOnce with failing storage returned nil error")
	}
	if !grantExists(t, pool, "kyc/u-1/a") {
		t.Fatal("grant row deleted although the object delete failed")
	}

	objs.SetError(nil)
	if _, err := sw.SweepOnce(context.Background(), now.Add(time.Hour)); err != nil {
		t.Fatalf("retry SweepOnce: %v", err)
	}
	if objs.Has("kyc/u-1/a") || grantExists(t, pool, "kyc/u-1/a") {
		t.Fatal("next sweep did not delete object and row")
	}
}

func TestAbandonedGrantWithoutObjectRemoved(t *testing.T) {
	pool := migratedPool(t)
	objs := objects.NewFake()
	seedGrant(t, pool, objs, "kyc/u-1/a", 3*time.Hour, false, false)

	if _, err := newSweeper(pool, objs).SweepOnce(context.Background(), now); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if grantExists(t, pool, "kyc/u-1/a") {
		t.Fatal("grant without an object was not removed")
	}
}
