package events_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

func codesOf(t *testing.T, pool *pgxpool.Pool, user string) []notificationv1.NotificationCode {
	t.Helper()
	var out []notificationv1.NotificationCode
	for _, n := range notificationsOf(t, pool, user) {
		out = append(out, n.GetCode())
	}
	slices.Reverse(out)
	return out
}

func wantCodes(t *testing.T, pool *pgxpool.Pool, user string, want ...notificationv1.NotificationCode) {
	t.Helper()
	if got := codesOf(t, pool, user); !slices.Equal(got, want) {
		t.Errorf("%s: codes = %v, want %v", user, got, want)
	}
}

func send(t *testing.T, h consume.Handler, id, typ string, msg proto.Message) {
	t.Helper()
	mustDeliver(t, h, envelopeOf(t, id, typ, msg))
}

func TestOneDecisionIsToldOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	decided := refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, false)
	changed := claim(orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED, 0)
	for range 2 {
		send(t, h, "d1", undoDecidedType, decided)
		send(t, h, "r1", returnChangedType, changed)
	}

	wantCodes(t, pool, "B1", codeDecidedBuyer)
	wantCodes(t, pool, "S1", codeDecidedSeller)
}

func TestAReturnThatGivesNothingIsToldOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	asked := claim(orderv1.ReturnStatus_RETURN_STATUS_PENDING, orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER)
	approved := claim(orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED)
	for _, e := range []*orderv1.ReturnChanged{asked, approved} {
		e.Kind, e.Lines, e.Money, e.Xu = orderv1.ReturnKind_RETURN_KIND_GOODS, claimLines(), 0, 0
	}
	decided := refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, false)
	worthNothing(decided, orderv1.UndoActor_UNDO_ACTOR_SYSTEM, 0)
	ruled := refund(orderv1.UndoActor_UNDO_ACTOR_DISPUTE, false)
	worthNothing(ruled, orderv1.UndoActor_UNDO_ACTOR_DISPUTE, 0)
	ruled.UndoId, ruled.OrderId, ruled.BuyerId = "U2", "O2", "B2"

	for range 2 {
		send(t, h, "n-asked", returnChangedType, asked)
		send(t, h, "n-approved", returnChangedType, approved)
		send(t, h, "n-decided", undoDecidedType, decided)
		send(t, h, "n-ruled", undoDecidedType, ruled)
	}

	wantCodes(t, pool, "B1", codeNothingDue)
	wantCodes(t, pool, "B2", codeNothingDue)
	wantCodes(t, pool, "S1", codeRequested, codeScheduledSeller, codeDecidedSeller, codeDecidedSeller)
}

func TestBothNoticesOrNone(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewOrderHandler(pool, nil)
	raw := envelopeOf(t, "e-pair", undoDecidedType, refund(orderv1.UndoActor_UNDO_ACTOR_STAFF, false))
	failInsertsFor(t, owner, "S1")

	requireTransient(t, deliver(h, raw))
	if got, ledger := totalNotifications(t, pool), ledgerRows(t, pool, "e-pair"); got != 0 || ledger != 0 {
		t.Fatalf("notifications = %d, ledger rows = %d, want none", got, ledger)
	}

	healInserts(t, owner)
	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)
	wantCodes(t, pool, "B1", codeDecidedBuyer)
	wantCodes(t, pool, "S1", codeDecidedSeller)
}

func run(t *testing.T, h consume.Handler, undoID string, channel orderv1.UndoChannel, buyer string, steps ...orderv1.UndoStage) {
	t.Helper()
	for i, stage := range steps {
		e := progress(stage, channel, 70000)
		e.UndoId, e.BuyerId = undoID, buyer
		if channel == channelNone && stage == stageRefused {
			e.Money = 0
		}
		send(t, h, fmt.Sprintf("%s-%d", undoID, i), undoProgressType, e)
	}
}

func TestADelayIsToldOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	send(t, h, "d1", undoDecidedType, refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, false))

	run(t, h, "U1", channelProvider, "B1", stageRefused, stageBooking, stageBooking, stageStuck, stageOnTheWay, stageStuck, stagePaid)

	wantCodes(t, pool, "B1", codeDecidedBuyer, codeDelayed, codeArrived)
	wantCodes(t, pool, "S1", codeDecidedSeller)
}

func TestLateMoneyIsExplainedBeforeADelay(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	run(t, h, "U1", channelNone, "B1", stageRefused, stageBooking, stageOnTheWay, stageStuck, stagePaid)
	run(t, h, "U2", channelNone, "B2", stageOnTheWay)
	run(t, h, "U3", channelNone, "B3", stagePaid)

	wantCodes(t, pool, "B1", codeLate, codeDelayed, codeArrived)
	wantCodes(t, pool, "B2", codeLate)
	wantCodes(t, pool, "B3", codeArrived)
	first := notificationsOf(t, pool, "B1")
	if p := first[len(first)-1].GetParams(); p.Amount != nil {
		t.Errorf("late money that payment refused names %d", p.GetAmount())
	}
	if p := one(t, pool, "B2").GetParams(); p.GetAmount() != 70000 {
		t.Errorf("late money names %d, want 70000", p.GetAmount())
	}
}

func TestAnErasedReaderGetsNoNotice(t *testing.T) {
	pool := newDB(t)
	var logs bytes.Buffer
	var mu sync.Mutex
	h := events.NewOrderHandler(pool, slog.New(slog.NewTextHandler(&lockedWriter{w: &logs, mu: &mu}, nil)))
	eraser := store.NewEraser(pool)
	ctx := context.Background()
	if _, err := eraser.Erase(ctx, "gone-buyer"); err != nil {
		t.Fatal(err)
	}
	late := progress(stagePaid, channelProvider, 70000)
	late.BuyerId = "gone-buyer"
	send(t, h, "e-after", undoProgressType, late)
	wantCodes(t, pool, "gone-buyer")

	for i := range 20 {
		buyer := fmt.Sprintf("racer-%d", i)
		e := progress(stagePaid, channelProvider, 70000)
		e.BuyerId, e.UndoId = buyer, buyer
		raw := envelopeOf(t, "e-race-"+buyer, undoProgressType, e)
		var wg sync.WaitGroup
		var erased, delivered error
		wg.Add(2)
		go func() { defer wg.Done(); _, erased = eraser.Erase(ctx, buyer) }()
		go func() { defer wg.Done(); delivered = deliver(h, raw) }()
		wg.Wait()
		if erased != nil || delivered != nil {
			t.Fatalf("erase %v, deliver %v", erased, delivered)
		}
		wantCodes(t, pool, buyer)
	}

	closed := progress(stageCashClosed, channelCash, 70000)
	closed.BuyerId = "gone-buyer"
	send(t, h, "e-closed", undoProgressType, closed)
	wantCodes(t, pool, "gone-buyer")
	wantCodes(t, pool, "S1", codeClosedSeller)

	mu.Lock()
	defer mu.Unlock()
	if out := logs.String(); strings.Contains(out, "gone-buyer") || strings.Contains(out, "racer-") {
		t.Errorf("logs name an id: %q", out)
	}
}

type lockedWriter struct {
	w  *bytes.Buffer
	mu *sync.Mutex
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func ageAndPurge(t *testing.T, owner *pgxpool.Pool, app *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := owner.Exec(ctx, `UPDATE notification_erased_users SET erased_at = now() - interval '20 days'`); err != nil {
		t.Fatal(err)
	}
	n, err := store.PurgeErasedSenders(ctx, app, time.Now().Add(-store.ErasedSenderRetention))
	if err != nil || n == 0 {
		t.Fatalf("purge = %d, %v", n, err)
	}
}

func TestCashThatMovesAfterTheMarkWasPurged(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	var logs bytes.Buffer
	h := events.NewOrderHandler(pool, slog.New(slog.NewTextHandler(&logs, nil)))
	for _, id := range []string{"gone-buyer", "gone-seller"} {
		if _, err := store.NewEraser(pool).Erase(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	ageAndPurge(t, owner, pool)

	said := progress(stageSaysPaid, channelCash, 70000)
	said.BuyerId, said.BuyerErased, said.ActorIsSeller = "gone-buyer", true, true
	send(t, h, "e-said", undoProgressType, said)
	closed := progress(stageCashClosed, channelCash, 70000)
	closed.BuyerId, closed.BuyerErased, closed.UndoId = "gone-buyer", true, "U2"
	send(t, h, "e-closed", undoProgressType, closed)
	asked := claim(orderv1.ReturnStatus_RETURN_STATUS_PENDING, orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER)
	asked.SellerId, asked.SellerErased = "gone-seller", true
	send(t, h, "e-claim", returnChangedType, asked)

	wantCodes(t, pool, "gone-buyer")
	wantCodes(t, pool, "gone-seller")
	wantCodes(t, pool, "S1", codeClosedSeller)
	if out := logs.String(); strings.Contains(out, "gone-") {
		t.Errorf("logs name an id: %q", out)
	}
}
