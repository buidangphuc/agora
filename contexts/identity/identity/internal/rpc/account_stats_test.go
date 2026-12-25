package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestGetAccountStatsBounds(t *testing.T) {
	e := newAccEnv(t)
	e.users.Stats = store.AccountStats{Weeks: []store.AccountWeek{{Week: "2026-12-21", New: 3}}, Accepted: 4, Refused: 5, NoAnswer: 6}
	for weeks, want := range map[int32]int{0: 12, 1: 1, 26: 26} {
		res, err := e.h.GetAccountStats(adminCtx(e.adminID), &identityv1.GetAccountStatsRequest{Weeks: weeks})
		if err != nil {
			t.Fatal(err)
		}
		if from := accNow.AddDate(0, 0, -7*(want-1)); e.users.StatsWeeks != want || !e.users.StatsFrom.Equal(from) {
			t.Errorf("%d weeks: asked for %d from %v, want %d from %v", weeks, e.users.StatsWeeks, e.users.StatsFrom, want, from)
		}
		p := res.GetPersonalisation()
		if len(res.GetWeeks()) != 1 || res.GetWeeks()[0].GetWeek() != "2026-12-21" || res.GetWeeks()[0].GetNewAccounts() != 3 ||
			p.GetAccepted() != 4 || p.GetRefused() != 5 || p.GetNoAnswer() != 6 {
			t.Errorf("response = %v", res)
		}
	}
	from := time.Date(2026, 1, 7, 0, 0, 0, 0, time.UTC)
	if _, err := e.h.GetAccountStats(adminCtx(e.adminID), &identityv1.GetAccountStatsRequest{From: timestamppb.New(from), Weeks: 4}); err != nil || !e.users.StatsFrom.Equal(from) {
		t.Errorf("from = %v, %v, want the requested one", e.users.StatsFrom, err)
	}
	for _, weeks := range []int32{-1, 27} {
		_, err := e.h.GetAccountStats(adminCtx(e.adminID), &identityv1.GetAccountStatsRequest{Weeks: weeks})
		wantCode(t, err, codes.InvalidArgument)
	}
}

func TestGetAccountStatsNeedsAdmin(t *testing.T) {
	e := newAccEnv(t)
	for name, c := range map[string]struct {
		ctx  context.Context
		code codes.Code
	}{
		"seller": {sellerCtx(), codes.PermissionDenied}, "service": {serviceCtx("service-notification", "identity.read"), codes.PermissionDenied},
		"anonymous": {context.Background(), codes.Unauthenticated},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.h.GetAccountStats(c.ctx, &identityv1.GetAccountStatsRequest{Weeks: 99})
			wantCode(t, err, c.code)
		})
	}
	if e.users.StatsWeeks != 0 {
		t.Error("a refused caller reached the store")
	}
}
