package store_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func confirmed(store.Voucher, bool) error { return nil }

func TestAnUnconfirmedDeletionChangesNothing(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresVoucherRepository(pool)
	ctx := t.Context()
	refused := errors.New("audit is down")
	for code, used := range map[string]bool{"UNUSED": false, "USED": true} {
		v := createPublic(t, repo, code, nil)
		saveAll(t, repo, "u1", v)
		if used {
			seedErasureReservation(t, pool, "r1", v.ID, "b1", 10)
		}
		rows := func() string {
			return rowJSON(t, pool, `SELECT to_jsonb(v)::text || (SELECT count(*) FROM voucher_saves s WHERE s.voucher_id = v.id) FROM vouchers v WHERE v.id = '`+v.ID+`'`)
		}
		before := rows()
		var told string
		var archive bool
		_, err := repo.Delete(ctx, v.ID, v.EndsAt, func(got store.Voucher, a bool) error {
			told, archive = got.Code, a
			return refused
		})
		if !errors.Is(err, refused) || told != v.Code || archive != used {
			t.Errorf("used=%v: err=%v, confirm got %q archive=%v", used, err, told, archive)
		}
		if after := rows(); before == "" || after != before {
			t.Errorf("used=%v: the voucher changed:\nbefore %s\nafter  %s", used, before, after)
		}
	}
}

func TestAReservationKeepsItsVoucherRow(t *testing.T) {
	pool := newTestPool(t)
	seedErasureVoucher(t, pool, "v1", "USED", store.VoucherKindStandard, "", "")
	seedErasureReservation(t, pool, "r1", "v1", "b1", 10)
	_, err := pool.Exec(t.Context(), `DELETE FROM vouchers WHERE id = 'v1'`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || (pgErr.Code != "23001" && pgErr.Code != "23503") {
		t.Errorf("deleting a used voucher = %v, want the database to refuse it", err)
	}
	if got := rowJSON(t, pool, `SELECT id FROM voucher_reservations`); got != "r1" {
		t.Errorf("reservations = %q, want r1", got)
	}
}

func TestTheArchiveKeepsReservationsAndDropsSaves(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresVoucherRepository(pool)
	ctx := t.Context()
	v := createPublic(t, repo, "USED", nil)
	saveAll(t, repo, "u1", v)
	saveAll(t, repo, "u2", v)
	seedErasureReservation(t, pool, "r1", v.ID, "b1", 10)
	seedErasureReservation(t, pool, "r2", v.ID, "b2", 20)
	if err := store.NewPostgresReservationRepository(pool).UpdateStatus(ctx, "r2", store.ReservationReleased); err != nil {
		t.Fatal(err)
	}
	before := reservationRows(t, pool)

	if _, err := repo.Delete(ctx, v.ID, myNow, confirmed); !errors.Is(err, store.ErrVoucherNotDeletable) {
		t.Fatalf("deleting a running voucher = %v, want ErrVoucherNotDeletable", err)
	}
	end := v.EndsAt
	archived, err := repo.Delete(ctx, v.ID, end, confirmed)
	if err != nil || !archived {
		t.Fatalf("Delete = %v err=%v, want an archive", archived, err)
	}
	got, err := repo.GetByID(ctx, v.ID)
	if err != nil || got.Active || !got.ArchivedAt.Equal(end) || !got.DeactivatedAt.Equal(end) {
		t.Errorf("archived voucher = %+v err=%v, want it inactive and archived at %v", got, err, end)
	}
	if after := reservationRows(t, pool); after != before {
		t.Errorf("reservations changed:\nbefore %s\nafter  %s", before, after)
	}
	if saves := rowJSON(t, pool, `SELECT user_id FROM voucher_saves`); saves != "" {
		t.Errorf("saves after the archive = %q, want none", saves)
	}
	if list, err := repo.List(ctx, "", 50, 0); err != nil || len(list) != 0 {
		t.Errorf("list after the archive = %v err=%v, want none", list, err)
	}
	if _, err := repo.Delete(ctx, v.ID, end, confirmed); !errors.Is(err, store.ErrVoucherNotFound) {
		t.Errorf("deleting an archived voucher = %v, want ErrVoucherNotFound", err)
	}
}

func TestAReservationAndADeletionNeverMissEachOther(t *testing.T) {
	pool := newTestPool(t)
	vouchers, holds := store.NewPostgresVoucherRepository(pool), store.NewPostgresReservationRepository(pool)
	ctx := t.Context()
	outcomes := map[string]int{}
	for i := range 60 {
		code := fmt.Sprintf("RACE-%02d", i)
		v := createPublic(t, vouchers, code, func(v *store.Voucher) { v.Quota = int64(i % 2 * 5) })
		if _, err := vouchers.Deactivate(ctx, v.ID, myNow); err != nil {
			t.Fatal(err)
		}
		type deletion struct {
			archived bool
			err      error
		}
		start, deleted, reserved := make(chan struct{}), make(chan deletion, 1), make(chan error, 1)
		go func() {
			<-start
			time.Sleep(time.Duration(i%6) * 500 * time.Microsecond)
			told := false
			archived, err := vouchers.Delete(ctx, v.ID, myNow, func(_ store.Voucher, archive bool) error {
				told = archive
				return nil
			})
			if err == nil && told != archived {
				err = fmt.Errorf("confirm was told archive=%v, the deletion archived=%v", told, archived)
			}
			deleted <- deletion{archived, err}
		}()
		go func() {
			<-start
			res := store.Reservation{ReservationID: code, VoucherID: v.ID, BuyerID: "b1", DiscountAmount: 10, ExpiresAt: myNow.Add(time.Minute)}
			var err error
			if v.Quota > 0 {
				_, _, err = holds.CreateGuarded(ctx, res, store.ReserveGuard{Quota: v.Quota}, myNow)
			} else {
				_, _, err = holds.Create(ctx, res)
			}
			reserved <- err
		}()
		close(start)
		del, reserveErr := <-deleted, <-reserved
		if del.err != nil {
			t.Fatalf("round %d: Delete: %v", i, del.err)
		}
		_, holdErr := holds.GetByReservationID(ctx, code)
		_, voucherErr := vouchers.GetByID(ctx, v.ID)
		switch {
		case reserveErr == nil && del.archived && holdErr == nil && voucherErr == nil:
			outcomes["archived"]++
		case errors.Is(reserveErr, store.ErrVoucherNotFound) && !del.archived && errors.Is(holdErr, store.ErrReservationNotFound) && errors.Is(voucherErr, store.ErrVoucherNotFound):
			outcomes["removed"]++
		default:
			t.Fatalf("round %d: reserve=%v archived=%v hold=%v voucher=%v", i, reserveErr, del.archived, holdErr, voucherErr)
		}
	}
	t.Logf("outcomes: %v", outcomes)
}

func TestAnArchivedVoucherTakesNoNewReservation(t *testing.T) {
	pool := newTestPool(t)
	vouchers, holds := store.NewPostgresVoucherRepository(pool), store.NewPostgresReservationRepository(pool)
	ctx := t.Context()
	v := createPublic(t, vouchers, "ARCHIVED", nil)
	seedErasureReservation(t, pool, "r1", v.ID, "b1", 10)
	if _, err := vouchers.Delete(ctx, v.ID, v.EndsAt, confirmed); err != nil {
		t.Fatal(err)
	}
	late := store.Reservation{ReservationID: "late", VoucherID: v.ID, BuyerID: "b1"}
	if _, _, err := holds.Create(ctx, late); !errors.Is(err, store.ErrVoucherInactive) {
		t.Errorf("Create on an archived voucher = %v, want ErrVoucherInactive", err)
	}
	if _, _, err := holds.CreateGuarded(ctx, late, store.ReserveGuard{Quota: 5}, myNow); !errors.Is(err, store.ErrVoucherInactive) {
		t.Errorf("CreateGuarded on an archived voucher = %v, want ErrVoucherInactive", err)
	}
}
