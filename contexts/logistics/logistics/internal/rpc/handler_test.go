package rpc_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/idempotency"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/rpc"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/store"
)

type audit struct {
	events []auditx.Event
	down   bool
}

func (a *audit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	if a.down {
		return errors.New("down")
	}
	a.events = append(a.events, ev)
	return nil
}

type fixture struct {
	h     *rpc.Handler
	s     *store.Postgres
	audit *audit
}

func setup(t *testing.T) fixture {
	t.Helper()
	pool, err := postgres.Open(context.Background(), config.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 10})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closePool(pool) })
	s := store.NewPostgres(pool)
	a := &audit{}
	return fixture{h: rpc.NewHandler(s, a, 72*time.Hour, slog.New(slog.DiscardHandler)), s: s, audit: a}
}

func closePool(p *pgxpool.Pool) { p.Close() }

func (f fixture) parcel(t *testing.T) parcel.Parcel {
	t.Helper()
	id := uuid.NewString()
	p := parcel.Parcel{
		Code: "CC" + id[:10], Direction: parcel.ToBuyer, OrderID: "order-" + id, BuyerID: "buyer-" + id,
		SellerID: "seller-" + id, ShopID: "shop-" + id, FromProvince: 1, ToProvince: 4, Currency: "VND",
	}
	if _, err := f.s.Create(context.Background(), id, p); err != nil {
		t.Fatal(err)
	}
	return p
}

func as(id string, scopes ...string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{Type: auth.TypeUser, ID: id, Scopes: scopes})
}

func admin() context.Context { return as("admin-1", staffperm.ShipmentView, staffperm.ShipmentEdit) }

func code(err error) codes.Code { return status.Code(err) }

func move(p parcel.Parcel, to logisticsv1.ParcelState, version int64) *logisticsv1.MoveParcelRequest {
	return &logisticsv1.MoveParcelRequest{Code: p.Code, ToState: to, ExpectedVersion: version, RequestKey: uuid.NewString()}
}

const pickedUp = logisticsv1.ParcelState_PARCEL_STATE_PICKED_UP

func TestStaffRPCsNeedTheirPermission(t *testing.T) {
	f := setup(t)
	p := f.parcel(t)
	for name, ctx := range map[string]context.Context{"anonymous": context.Background(), "buyer": as(p.BuyerID)} {
		want := codes.PermissionDenied
		if name == "anonymous" {
			want = codes.Unauthenticated
		}
		_, list := f.h.ListParcels(ctx, &logisticsv1.ListParcelsRequest{})
		_, get := f.h.GetParcel(ctx, &logisticsv1.GetParcelRequest{Code: p.Code})
		_, stats := f.h.GetParcelStats(ctx, &logisticsv1.GetParcelStatsRequest{})
		_, one := f.h.MoveParcel(ctx, move(p, pickedUp, 1))
		_, many := f.h.MoveParcels(ctx, &logisticsv1.MoveParcelsRequest{Moves: []*logisticsv1.MoveParcelRequest{move(p, pickedUp, 1)}})
		for rpcName, err := range map[string]error{"list": list, "get": get, "stats": stats, "move": one, "moves": many} {
			if code(err) != want {
				t.Errorf("%s %s = %v, want %v", name, rpcName, err, want)
			}
		}
	}
	if _, err := f.h.MoveParcel(as("viewer", staffperm.ShipmentView), move(p, pickedUp, 1)); code(err) != codes.PermissionDenied {
		t.Errorf("view only moved: %v", err)
	}
	if len(f.audit.events) != 0 {
		t.Errorf("audit = %v", f.audit.events)
	}
}

func TestAMoveIsAuditedAndAnswersTheParcel(t *testing.T) {
	f := setup(t)
	p := f.parcel(t)
	req := move(p, pickedUp, 1)
	req.Note = "call 0900000000"
	resp, err := f.h.MoveParcel(admin(), req)
	if err != nil {
		t.Fatal(err)
	}
	got := resp.GetResult().GetParcel()
	if got.GetState() != pickedUp || got.GetVersion() != 2 || len(got.GetAllowedMoves()) != 3 {
		t.Fatalf("parcel = %v", got)
	}
	if len(f.audit.events) != 1 {
		t.Fatalf("audit = %v", f.audit.events)
	}
	ev := f.audit.events[0]
	if ev.ActorID != "admin-1" || ev.Action != auditx.ActionParcelMove || ev.TargetType != auditx.TargetParcel || ev.TargetID != p.Code || ev.Metadata["to_state"] != "picked_up" ||
		ev.Metadata["expected_version"] != "1" || ev.Metadata["request_key"] != req.RequestKey {
		t.Fatalf("audit event = %+v", ev)
	}
	for _, v := range ev.Metadata {
		if strings.Contains(v, "0900") {
			t.Fatal("the note reached the audit trail")
		}
	}
	detail, err := f.h.GetParcel(admin(), &logisticsv1.GetParcelRequest{Code: p.Code})
	if err != nil || len(detail.GetEvents()) != 2 || detail.GetEvents()[1].GetActorId() != "admin-1" || detail.GetEvents()[1].GetNote() != req.Note {
		t.Fatalf("detail = %v, %v", detail, err)
	}
}

func TestAuditDownMovesNothing(t *testing.T) {
	f := setup(t)
	p, q := f.parcel(t), f.parcel(t)
	f.audit.down = true
	_, one := f.h.MoveParcel(admin(), move(p, pickedUp, 1))
	_, many := f.h.MoveParcels(admin(), &logisticsv1.MoveParcelsRequest{Moves: []*logisticsv1.MoveParcelRequest{move(q, pickedUp, 1)}})
	if code(one) != codes.Unavailable || code(many) != codes.Unavailable {
		t.Fatalf("errors = %v, %v", one, many)
	}
	for _, c := range []string{p.Code, q.Code} {
		got, events, err := f.s.Get(context.Background(), c)
		if err != nil || got.Version != 1 || len(events) != 1 {
			t.Fatalf("parcel = %+v, %v", got, err)
		}
	}
}

func TestMovesAnswerARefusalEach(t *testing.T) {
	f := setup(t)
	a, b, c := f.parcel(t), f.parcel(t), f.parcel(t)
	resp, err := f.h.MoveParcels(admin(), &logisticsv1.MoveParcelsRequest{Moves: []*logisticsv1.MoveParcelRequest{
		move(a, pickedUp, 1),
		move(b, pickedUp, 9),
		move(c, logisticsv1.ParcelState_PARCEL_STATE_DELIVERED, 1),
		move(c, logisticsv1.ParcelState_PARCEL_STATE_CANCELLED, 1),
		move(parcel.Parcel{Code: "CCnone"}, pickedUp, 1),
	}})
	if err != nil {
		t.Fatal(err)
	}
	var got []logisticsv1.MoveRefusal
	for _, r := range resp.GetResults() {
		got = append(got, r.GetRefusal())
	}
	want := []logisticsv1.MoveRefusal{
		0,
		logisticsv1.MoveRefusal_MOVE_REFUSAL_VERSION_CHANGED,
		logisticsv1.MoveRefusal_MOVE_REFUSAL_MOVE_NOT_ALLOWED,
		logisticsv1.MoveRefusal_MOVE_REFUSAL_REASON_REQUIRED,
		logisticsv1.MoveRefusal_MOVE_REFUSAL_NOT_FOUND,
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("result %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestBadMovesAreRefusedBeforeTheAudit(t *testing.T) {
	f := setup(t)
	p := f.parcel(t)
	long := move(p, pickedUp, 1)
	long.Note = strings.Repeat("ă", 201)
	noKey := move(p, pickedUp, 1)
	noKey.RequestKey = ""
	longKey := move(p, pickedUp, 1)
	longKey.RequestKey = strings.Repeat("k", idempotency.MaxLen+1)
	for name, req := range map[string]*logisticsv1.MoveParcelRequest{
		"long key": longKey, "long note": long, "no key": noKey, "no state": move(p, 0, 1), "unknown state": move(p, 99, 1),
	} {
		if _, err := f.h.MoveParcel(admin(), req); code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
	many := make([]*logisticsv1.MoveParcelRequest, 51)
	for i := range many {
		many[i] = move(p, pickedUp, 1)
	}
	for _, moves := range [][]*logisticsv1.MoveParcelRequest{nil, many} {
		if _, err := f.h.MoveParcels(admin(), &logisticsv1.MoveParcelsRequest{Moves: moves}); code(err) != codes.InvalidArgument {
			t.Errorf("%d moves: %v", len(moves), err)
		}
	}
	if len(f.audit.events) != 0 {
		t.Errorf("audit = %v", f.audit.events)
	}
}

func TestListAndStats(t *testing.T) {
	f := setup(t)
	first, second := f.parcel(t), f.parcel(t)
	resp, err := f.h.ListParcels(admin(), &logisticsv1.ListParcelsRequest{PageSize: 1})
	if err != nil || len(resp.GetParcels()) != 1 || resp.GetParcels()[0].GetCode() != second.Code || resp.GetNextPageToken() == "" {
		t.Fatalf("page 1 = %v, %v", resp, err)
	}
	next, err := f.h.ListParcels(admin(), &logisticsv1.ListParcelsRequest{PageSize: 1, PageToken: resp.GetNextPageToken()})
	if err != nil || len(next.GetParcels()) != 1 || next.GetParcels()[0].GetCode() != first.Code || next.GetNextPageToken() != "" {
		t.Fatalf("page 2 = %v, %v", next, err)
	}
	if _, err := f.h.ListParcels(admin(), &logisticsv1.ListParcelsRequest{PageToken: "!"}); code(err) != codes.InvalidArgument {
		t.Errorf("bad token: %v", err)
	}
	if _, err := f.h.ListParcels(admin(), &logisticsv1.ListParcelsRequest{States: []logisticsv1.ParcelState{0}}); code(err) != codes.InvalidArgument {
		t.Errorf("bad state: %v", err)
	}
	stats, err := f.h.GetParcelStats(admin(), &logisticsv1.GetParcelStatsRequest{})
	if err != nil || len(stats.GetStates()) != 1 || stats.GetStates()[0].GetCount() != 2 {
		t.Fatalf("stats = %v, %v", stats, err)
	}
}

func TestTrackingIsForThePartiesOnly(t *testing.T) {
	f := setup(t)
	p := f.parcel(t)
	req := move(p, pickedUp, 1)
	req.Note = "secret"
	if _, err := f.h.MoveParcel(admin(), req); err != nil {
		t.Fatal(err)
	}
	byCode := &logisticsv1.GetTrackingRequest{By: &logisticsv1.GetTrackingRequest_Code{Code: p.Code}}
	byOrder := &logisticsv1.GetTrackingRequest{By: &logisticsv1.GetTrackingRequest_OrderId{OrderId: p.OrderID}}
	for name, ctx := range map[string]context.Context{"buyer": as(p.BuyerID), "seller": as(p.SellerID), "staff": admin()} {
		for _, r := range []*logisticsv1.GetTrackingRequest{byCode, byOrder} {
			got, err := f.h.GetTracking(ctx, r)
			if err != nil || len(got.GetParcels()) != 1 || len(got.GetParcels()[0].GetSteps()) != 2 || strings.Contains(got.String(), "secret") || strings.Contains(got.String(), "admin-1") {
				t.Errorf("%s: %v, %v", name, got, err)
			}
		}
	}
	for _, r := range []*logisticsv1.GetTrackingRequest{byCode, byOrder} {
		if _, err := f.h.GetTracking(as("another-buyer"), r); code(err) != codes.NotFound {
			t.Errorf("stranger: %v", err)
		}
	}
	if _, err := f.h.GetTracking(context.Background(), byCode); code(err) != codes.Unauthenticated {
		t.Errorf("anonymous: %v", err)
	}
	if _, err := f.h.GetTracking(admin(), &logisticsv1.GetTrackingRequest{}); code(err) != codes.InvalidArgument {
		t.Errorf("no key: %v", err)
	}
}
