package voucher_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/voucher"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type discardAudit struct{}

func (discardAudit) WriteAuditEvent(context.Context, auditx.Event) error { return nil }

func raceSvc(t *testing.T) (*voucher.Service, *pgxpool.Pool, store.VoucherRepository) {
	t.Helper()
	return raceSvcOn(t, testkit.MigratedDB(t))
}

func raceSvcOn(t *testing.T, db testkit.DB) (*voucher.Service, *pgxpool.Pool, store.VoucherRepository) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), db.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	vrepo := store.NewPostgresVoucherRepository(pool)
	rrepo := store.NewPostgresReservationRepository(pool)
	return voucher.New(vrepo, rrepo, auditx.NewGate(discardAudit{}, nil), nil), pool, vrepo
}

func TestPerUserLimitRace(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	now := time.Now().UTC()
	if _, err := vrepo.Create(ctx, store.Voucher{
		Code: "RACE1", Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: 100, PerUserLimit: 1,
		Kind: store.VoucherKindStandard, Active: true, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("create voucher: %v", err)
	}

	const n = 10
	type outcome struct {
		res voucher.ReserveResult
		err error
	}
	results := make([]outcome, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			id := "race-" + string(rune('a'+i))
			res, err := svc.ValidateAndReserve(ctx, id, "RACE1", "buyer-race", 5000, "")
			results[i] = outcome{res, err}
		}()
	}
	close(start)
	wg.Wait()

	valid, limited := 0, 0
	for i, o := range results {
		if o.err != nil {
			t.Fatalf("call %d: %v", i, o.err)
		}
		switch {
		case o.res.Valid:
			valid++
		case o.res.Refusal == promotionv1.VoucherRefusal_VOUCHER_REFUSAL_PER_USER_LIMIT:
			limited++
		default:
			t.Fatalf("call %d: unexpected result %+v", i, o.res)
		}
	}
	if valid != 1 || limited != n-1 {
		t.Fatalf("valid=%d limited=%d, want 1 and %d", valid, limited, n-1)
	}
	var holds int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM voucher_reservations WHERE buyer_id = 'buyer-race'`).Scan(&holds); err != nil || holds != 1 {
		t.Fatalf("hold rows = %d err=%v, want 1", holds, err)
	}
}

func seedRaceVoucher(t *testing.T, vrepo store.VoucherRepository, code string, quota int64, perUser int32) store.Voucher {
	t.Helper()
	now := time.Now().UTC()
	v, err := vrepo.Create(t.Context(), store.Voucher{
		Code: code, Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: quota, PerUserLimit: perUser,
		Kind: store.VoucherKindStandard, Active: true, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("create voucher %s: %v", code, err)
	}
	return v
}

func usedOf(t *testing.T, pool *pgxpool.Pool, id string) int64 {
	t.Helper()
	var used int64
	if err := pool.QueryRow(t.Context(), `SELECT used FROM vouchers WHERE id = $1`, id).Scan(&used); err != nil {
		t.Fatal(err)
	}
	return used
}

func TestQuotaRaceAtReserve(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "QRACE", 5, 0)

	const n = 20
	type outcome struct {
		res voucher.ReserveResult
		err error
	}
	results := make([]outcome, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := svc.ValidateAndReserve(ctx, fmt.Sprintf("qr-%d", i), "QRACE", fmt.Sprintf("buyer-%d", i), 5000, "")
			results[i] = outcome{res, err}
		}()
	}
	close(start)
	wg.Wait()

	valid, exhausted := 0, 0
	for i, o := range results {
		if o.err != nil {
			t.Fatalf("call %d: %v", i, o.err)
		}
		switch {
		case o.res.Valid:
			valid++
		case o.res.Refusal == promotionv1.VoucherRefusal_VOUCHER_REFUSAL_QUOTA_EXHAUSTED:
			exhausted++
		default:
			t.Fatalf("call %d: unexpected result %+v", i, o.res)
		}
	}
	if valid != 5 || exhausted != n-5 {
		t.Fatalf("valid=%d exhausted=%d, want 5 and %d", valid, exhausted, n-5)
	}
	var holds int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM voucher_reservations WHERE voucher_id = $1`, v.ID).Scan(&holds); err != nil || holds != 5 {
		t.Fatalf("hold rows = %d err=%v, want 5", holds, err)
	}
	if u := usedOf(t, pool, v.ID); u != 0 {
		t.Fatalf("used = %d, want 0 before commits", u)
	}
}

func TestQuotaRaceQuotaOneAcrossBuyers(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "QONE", 1, 0)

	const n = 12
	valid := make([]bool, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := svc.ValidateAndReserve(ctx, fmt.Sprintf("q1-%d", i), "QONE", fmt.Sprintf("b-%d", i), 5000, "")
			if err != nil {
				t.Errorf("call %d: %v", i, err)
				return
			}
			valid[i] = res.Valid
		}()
	}
	close(start)
	wg.Wait()
	got := 0
	for _, ok := range valid {
		if ok {
			got++
		}
	}
	if got != 1 {
		t.Fatalf("valid reserves = %d, want 1", got)
	}
	var holds int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM voucher_reservations WHERE voucher_id = $1`, v.ID).Scan(&holds); err != nil || holds != 1 {
		t.Fatalf("hold rows = %d err=%v, want 1", holds, err)
	}
}

func TestConcurrentCommitIncrementsOnce(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "CCOMMIT", 5, 0)
	if res, err := svc.ValidateAndReserve(ctx, "cc-1", "CCOMMIT", "buyer-1", 5000, ""); err != nil || !res.Valid {
		t.Fatalf("reserve: %+v %v", res, err)
	}

	const n = 10
	committed := make([]bool, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := svc.CommitReservation(ctx, "cc-1")
			if err != nil {
				t.Errorf("commit %d: %v", i, err)
			}
			committed[i] = ok
		}()
	}
	close(start)
	wg.Wait()
	for i, ok := range committed {
		if !ok {
			t.Fatalf("commit %d returned committed=false", i)
		}
	}
	if u := usedOf(t, pool, v.ID); u != 1 {
		t.Fatalf("used = %d, want 1", u)
	}
}

func TestCommitReleaseRaceHasOneWinner(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "CRACE", 100, 0)

	for run := 0; run < 50; run++ {
		id := fmt.Sprintf("cr-%d", run)
		if res, err := svc.ValidateAndReserve(ctx, id, "CRACE", fmt.Sprintf("buyer-%d", run), 5000, ""); err != nil || !res.Valid {
			t.Fatalf("run %d reserve: %+v %v", run, res, err)
		}
		before := usedOf(t, pool, v.ID)
		var commitOK, releaseOK bool
		var commitErr, releaseErr error
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			commitOK, commitErr = svc.CommitReservation(ctx, id)
		}()
		go func() {
			defer wg.Done()
			<-start
			releaseOK, releaseErr = svc.ReleaseReservation(ctx, id)
		}()
		close(start)
		wg.Wait()
		if commitErr != nil || releaseErr != nil {
			t.Fatalf("run %d: commit err=%v release err=%v", run, commitErr, releaseErr)
		}
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM voucher_reservations WHERE reservation_id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if after := usedOf(t, pool, v.ID); !releaseOK || status != "released" || after != before {
			t.Fatalf("run %d: status %q commit=%v release=%v used %d->%d, want released with the use of before", run, status, commitOK, releaseOK, before, after)
		}
	}
	if u := usedOf(t, pool, v.ID); u != 0 {
		t.Fatalf("used = %d, want 0", u)
	}
}

func TestReleasesAtOnceGiveOneUseBack(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "RBACK", 5, 0)
	for _, id := range []string{"rb-1", "rb-2"} {
		if res, err := svc.ValidateAndReserve(ctx, id, "RBACK", "buyer-"+id, 5000, ""); err != nil || !res.Valid {
			t.Fatalf("reserve %s: %+v %v", id, res, err)
		}
		if ok, err := svc.CommitReservation(ctx, id); err != nil || !ok {
			t.Fatalf("commit %s: ok=%v err=%v", id, ok, err)
		}
	}

	const n = 10
	released := make([]bool, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := svc.ReleaseReservation(ctx, "rb-1")
			if err != nil {
				t.Errorf("release %d: %v", i, err)
			}
			released[i] = ok
		}()
	}
	close(start)
	wg.Wait()
	for i, ok := range released {
		if !ok {
			t.Fatalf("release %d returned released=false", i)
		}
	}
	if u := usedOf(t, pool, v.ID); u != 1 {
		t.Fatalf("used = %d, want 1", u)
	}
}

func TestAFailedReleaseLeavesTheHoldCommitted(t *testing.T) {
	db := testkit.MigratedDB(t)
	svc, pool, vrepo := raceSvcOn(t, db)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "RFAIL", 5, 0)
	if res, err := svc.ValidateAndReserve(ctx, "rf-1", "RFAIL", "buyer-1", 5000, ""); err != nil || !res.Valid {
		t.Fatalf("reserve: %+v %v", res, err)
	}
	if ok, err := svc.CommitReservation(ctx, "rf-1"); err != nil || !ok {
		t.Fatalf("commit: ok=%v err=%v", ok, err)
	}
	owner, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(context.WithoutCancel(ctx)) })
	if _, err := owner.Exec(ctx, `ALTER TABLE vouchers ADD CONSTRAINT refuse_return CHECK (used <> 0)`); err != nil {
		t.Fatalf("add constraint: %v", err)
	}

	if ok, err := svc.ReleaseReservation(ctx, "rf-1"); err == nil || ok {
		t.Fatalf("release: ok=%v err=%v, want the refused count to fail it", ok, err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM voucher_reservations WHERE reservation_id = 'rf-1'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if u := usedOf(t, pool, v.ID); status != "committed" || u != 1 {
		t.Fatalf("status = %q used = %d, want committed and 1", status, u)
	}
}

func TestBoundHoldKeepsQuotaAcrossCommitRaceAtReserve(t *testing.T) {
	svc, pool, vrepo := raceSvc(t)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "QCOMMIT", 1, 0)
	if res, err := svc.ValidateAndReserve(ctx, "qc-0", "QCOMMIT", "buyer-0", 5000, ""); err != nil || !res.Valid {
		t.Fatalf("reserve: %+v %v", res, err)
	}
	if ok, err := svc.BindReservation(ctx, "qc-0", "order-0"); err != nil || !ok {
		t.Fatalf("bind: %v %v", ok, err)
	}
	const n = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	validCount := 0
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		if ok, err := svc.CommitReservation(ctx, "qc-0"); err != nil || !ok {
			t.Errorf("commit: %v %v", ok, err)
		}
	}()
	for i := 1; i <= n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := svc.ValidateAndReserve(ctx, fmt.Sprintf("qc-%d", i), "QCOMMIT", fmt.Sprintf("buyer-%d", i), 5000, "")
			if err != nil {
				t.Errorf("reserve %d: %v", i, err)
				return
			}
			if res.Valid {
				mu.Lock()
				validCount++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	if validCount != 0 {
		t.Fatalf("reserves valid while the only unit was held or used = %d, want 0", validCount)
	}
	if u := usedOf(t, pool, v.ID); u != 1 {
		t.Fatalf("used = %d, want 1", u)
	}
}

func TestUpdateVoucherChangesAllFieldsOrNone(t *testing.T) {
	// Scenario: A failed update of several fields changes none
	db := testkit.MigratedDB(t)
	svc, _, vrepo := raceSvcOn(t, db)
	ctx := t.Context()
	v := seedRaceVoucher(t, vrepo, "ATOMIC", 10, 1)
	owner, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(context.WithoutCancel(ctx)) })
	if _, err := owner.Exec(ctx, `ALTER TABLE vouchers ADD CONSTRAINT refuse_limit CHECK (per_user_limit <> 7)`); err != nil {
		t.Fatalf("add constraint: %v", err)
	}
	ends, quota, limit := time.Now().UTC().Add(72*time.Hour).Truncate(time.Microsecond), int64(50), int32(7)
	params := voucher.UpdateVoucherParams{VoucherID: v.ID, AuditActorID: "admin-1", EndsAt: &ends, Quota: &quota, PerUserLimit: &limit}
	if _, err := svc.UpdateVoucher(ctx, params); err == nil {
		t.Fatal("UpdateVoucher succeeded, want the refused limit to fail it")
	}
	got, err := vrepo.GetByID(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quota != 10 || got.PerUserLimit != 1 || got.EndsAt.Equal(ends) {
		t.Fatalf("after a failed update = quota %d limit %d ends %v, want nothing changed", got.Quota, got.PerUserLimit, got.EndsAt)
	}

	limit = 3
	got, err = svc.UpdateVoucher(ctx, params)
	if err != nil {
		t.Fatalf("UpdateVoucher: %v", err)
	}
	if got.Quota != 50 || got.PerUserLimit != 3 || !got.EndsAt.Equal(ends) {
		t.Fatalf("updated = quota %d limit %d ends %v, want 50, 3, %v", got.Quota, got.PerUserLimit, got.EndsAt, ends)
	}
}
