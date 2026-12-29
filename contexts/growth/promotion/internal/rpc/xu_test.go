package rpc_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const xuPerCheckIn = 200

func startXu(t *testing.T, clock *time.Time) promotionv1.XuServiceClient {
	t.Helper()
	pool := newPostgres(t)
	h := rpc.NewXuHandler(store.NewPostgresXuRepository(pool), xuPerCheckIn, slog.New(slog.DiscardHandler)).
		WithClock(func() time.Time { return *clock })
	return promotionv1.NewXuServiceClient(startRig(t, rigOpts{xu: h}).conn)
}

type checkInStep struct {
	at     time.Time
	earned int64
	streak int32
	day    time.Time
}

func checkInsOf(t *testing.T, steps []checkInStep) {
	t.Helper()
	var now time.Time
	c := startXu(t, &now)
	for _, s := range steps {
		now = s.at
		got, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if got.GetEarnedXu() != s.earned || got.GetStreak() != s.streak {
			t.Errorf("%s: earned %d with streak %d, want %d with %d", s.at, got.GetEarnedXu(), got.GetStreak(), s.earned, s.streak)
		}
		mine, err := c.GetMyXu(buyerCtx(t), &promotionv1.GetMyXuRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if last := mine.GetLastCheckin().AsTime(); !last.Equal(s.day) || mine.GetBalanceXu() != got.GetBalanceXu() {
			t.Errorf("%s: stored day %s and balance %d, want %s and %d", s.at, last, mine.GetBalanceXu(), s.day, got.GetBalanceXu())
		}
	}
}

func sept(d, h, m int) time.Time { return time.Date(2026, time.September, d, h, m, 0, 0, time.UTC) }

func TestCheckInCountsOncePerVietnamDay(t *testing.T) {
	checkInsOf(t, []checkInStep{
		{at: sept(3, 23, 30), earned: xuPerCheckIn, streak: 1, day: sept(4, 0, 0)},
		{at: sept(4, 0, 30), earned: 0, streak: 1, day: sept(4, 0, 0)},
	})
}

func TestCheckInStreakContinuesOverVietnamMidnight(t *testing.T) {
	checkInsOf(t, []checkInStep{
		{at: sept(4, 16, 59), earned: xuPerCheckIn, streak: 1, day: sept(4, 0, 0)},
		{at: sept(4, 17, 0), earned: xuPerCheckIn, streak: 2, day: sept(5, 0, 0)},
	})
}

func TestXuOfACallerAreOnlyForSignedInUsers(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	calls := map[string]func(context.Context) error{
		"CheckIn": func(ctx context.Context) error { _, err := c.CheckIn(ctx, &promotionv1.CheckInRequest{}); return err },
		"GetMyXu": func(ctx context.Context) error { _, err := c.GetMyXu(ctx, &promotionv1.GetMyXuRequest{}); return err },
		"ListMyXuEntries": func(ctx context.Context) error {
			_, err := c.ListMyXuEntries(ctx, &promotionv1.ListMyXuEntriesRequest{})
			return err
		},
	}
	for name, call := range calls {
		if got := code(call(anonCtx(t))); got != codes.Unauthenticated {
			t.Errorf("%s of a visitor = %v, want Unauthenticated", name, got)
		}
		if got := code(call(orderSvcCtx(t))); got != codes.PermissionDenied {
			t.Errorf("%s of a service = %v, want PermissionDenied", name, got)
		}
		if err := call(buyerCtx(t)); err != nil {
			t.Errorf("%s of a buyer: %v", name, err)
		}
	}
}

func TestXuHistoryIsPagedPerUser(t *testing.T) {
	now := sept(1, 3, 0)
	c := startXu(t, &now)
	for range 3 {
		if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
			t.Fatal(err)
		}
		now = now.AddDate(0, 0, 1)
	}
	var seen []*promotionv1.XuEntry
	cursor := ""
	for range 2 {
		page, err := c.ListMyXuEntries(buyerCtx(t), &promotionv1.ListMyXuEntriesRequest{Page: &commonv1.PageRequest{PageSize: 2, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, page.GetEntries()...)
		cursor = page.GetPage().GetNextCursor()
	}
	if len(seen) != 3 || cursor != "" {
		t.Fatalf("two pages hold %d entries and next %q, want 3 and none", len(seen), cursor)
	}
	if e := seen[0]; e.GetKind() != promotionv1.XuEntryKind_XU_ENTRY_KIND_CHECK_IN || e.GetAmountXu() != xuPerCheckIn || !e.GetCreatedAt().AsTime().Equal(sept(3, 3, 0)) {
		t.Errorf("first entry = %v, want the last check-in", e)
	}
	if _, err := c.ListMyXuEntries(buyerCtx(t), &promotionv1.ListMyXuEntriesRequest{Page: &commonv1.PageRequest{Cursor: "%%"}}); code(err) != codes.InvalidArgument {
		t.Errorf("a broken cursor = %v, want InvalidArgument", code(err))
	}
	other, err := c.ListMyXuEntries(sellerCtx(t), &promotionv1.ListMyXuEntriesRequest{})
	if err != nil || len(other.GetEntries()) != 0 {
		t.Errorf("another user reads %v, err=%v", other.GetEntries(), err)
	}
}

func TestXuLiabilityNeedsXuView(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	for name, ctx := range map[string]context.Context{
		"buyer":                     buyerCtx(t),
		"admin and promotion.admin": authCtx(t, "admin-2", "admin", "promotion.admin"),
		"service with xu.view":      principalCtx(t, "svc-ops", "service", "xu.view"),
		"member with voucher.view":  authCtx(t, "staff-2", "voucher.view"),
	} {
		if _, err := c.GetXuLiability(ctx, &promotionv1.GetXuLiabilityRequest{}); code(err) != codes.PermissionDenied {
			t.Errorf("%s = %v, want PermissionDenied", name, code(err))
		}
	}
	got, err := c.GetXuLiability(authCtx(t, "staff-1", "xu.view"), &promotionv1.GetXuLiabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetOpenXu() != xuPerCheckIn || got.GetExpiringXu() != 0 || len(got.GetEarned()) != 1 ||
		got.GetEarned()[0].GetKind() != promotionv1.XuEntryKind_XU_ENTRY_KIND_CHECK_IN || got.GetEarned()[0].GetAmountXu() != xuPerCheckIn {
		t.Errorf("report = %v, want one check-in", got)
	}
}

func TestAnXuEntryNamesItsOrder(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	svc := orderSvcCtx(t)
	if _, err := c.HoldXu(svc, holdReq("c1", xuShare("o1", 50))); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ReleaseXu(svc, releaseOrder("o1")); err != nil {
		t.Fatal(err)
	}
	got, err := c.ListMyXuEntries(buyerCtx(t), &promotionv1.ListMyXuEntriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	orders := map[promotionv1.XuEntryKind]string{}
	for _, e := range got.GetEntries() {
		orders[e.GetKind()] = e.GetOrderId()
	}
	want := map[promotionv1.XuEntryKind]string{
		promotionv1.XuEntryKind_XU_ENTRY_KIND_CHECK_IN: "",
		promotionv1.XuEntryKind_XU_ENTRY_KIND_SPEND:    "o1",
		promotionv1.XuEntryKind_XU_ENTRY_KIND_RETURN:   "o1",
	}
	for kind, order := range want {
		if found, ok := orders[kind]; !ok || found != order {
			t.Errorf("%v names the order %q, want %q", kind, found, order)
		}
	}
}
