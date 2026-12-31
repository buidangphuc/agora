package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type failer interface {
	Helper()
	Fatalf(format string, args ...any)
}

type published struct {
	Type, Referee string
	Payload       []byte
}

type backend struct {
	repo   store.ReferralRepository
	outbox func(failer) []published
	reset  func(failer)
}

func openEnvelope(t failer, value []byte) []byte {
	t.Helper()
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return env.GetPayload()
}

func fakeBackend() *backend {
	mem := fake.NewInMemoryReferralRepo()
	b := &backend{repo: mem}
	b.outbox = func(t failer) []published {
		t.Helper()
		var out []published
		for _, row := range mem.OutboxRows() {
			out = append(out, published{Type: row.EventType, Referee: row.AggregateID, Payload: openEnvelope(t, row.Payload)})
		}
		return out
	}
	b.reset = func(failer) {
		mem = fake.NewInMemoryReferralRepo()
		b.repo = mem
	}
	return b
}

func postgresBackend(t *testing.T) *backend {
	t.Helper()
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	return &backend{
		repo: store.NewPostgresReferralRepo(pool),
		outbox: func(t failer) []published {
			t.Helper()
			rows, err := pool.Query(context.Background(), `SELECT event_type, aggregate_id, payload FROM referral_outbox_events ORDER BY seq`)
			if err != nil {
				t.Fatalf("read outbox: %v", err)
			}
			out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[published])
			if err != nil {
				t.Fatalf("scan outbox: %v", err)
			}
			for i := range out {
				out[i].Payload = openEnvelope(t, out[i].Payload)
			}
			return out
		},
		reset: func(t failer) {
			t.Helper()
			if _, err := owner.Exec(context.Background(), `TRUNCATE referral_codes, referrals, referral_rewards, referral_accounts,
				referral_buyer_orders, referral_processed_events, referral_outbox_events, referral_closed_orders`); err != nil {
				t.Fatalf("reset tables: %v", err)
			}
		},
	}
}

func onEachBackend(t *testing.T, check func(*testing.T, *backend)) {
	t.Helper()
	t.Run("fake", func(t *testing.T) { check(t, fakeBackend()) })
	t.Run("postgres", func(t *testing.T) { check(t, postgresBackend(t)) })
}
