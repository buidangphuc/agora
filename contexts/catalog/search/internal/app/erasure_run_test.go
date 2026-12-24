package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func adminClient(t *testing.T, brokers string) *kadm.Client {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return kadm.NewClient(client)
}

func committedOffset(t *testing.T, admin *kadm.Client, group, topic string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), idxWait)
	defer cancel()
	offsets, err := admin.FetchOffsets(ctx, group)
	if err != nil {
		t.Fatalf("fetch offsets of %s: %v", group, err)
	}
	var total int64
	offsets.Each(func(o kadm.OffsetResponse) {
		if o.Topic == topic && o.At > 0 {
			total += o.At
		}
	})
	return total
}

func TestRunIndexerErasesTheSavedSearchesOfAnErasedUserAfterAnUndecodableRecord(t *testing.T) {
	const erased, other, parkedTopic = "user-erased", "user-other", "identity.events.search.dlq"
	var pool *pgxpool.Pool
	_, brokers := startIndexerWithStub(t, func(s *config.IndexerSettings) {
		if _, err := adminClient(t, s.Kafka.Brokers).CreateTopic(t.Context(), 1, 1, nil, parkedTopic); err != nil {
			t.Fatalf("create %s: %v", parkedTopic, err)
		}
		if err := migrate.Up(t.Context(), s.Postgres.URL, store.Migrations()); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		var err error
		if pool, err = pgxpool.New(t.Context(), s.Postgres.URL); err != nil {
			t.Fatalf("pool: %v", err)
		}
		t.Cleanup(pool.Close)
		saved := store.NewPostgresSavedSearchRepository(pool)
		for id, user := range map[string]string{"s1": erased, "s2": erased, "s3": other} {
			if _, err := saved.Create(t.Context(), store.SavedSearch{ID: id, UserID: user, Query: "bike"}); err != nil {
				t.Fatalf("seed saved search: %v", err)
			}
		}
	})
	savedIDs := func() string {
		var ids string
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(id, ',' ORDER BY id), '') FROM saved_searches`).Scan(&ids); err != nil {
			t.Fatalf("read saved searches: %v", err)
		}
		return ids
	}

	poison := []byte{0xff, 0xff, 0xff}
	produceRecord(t, brokers, erasureTopic, []byte(erased), poison)
	produceRecord(t, brokers, erasureTopic, []byte(erased),
		envelope(t, "platform.identity.v1.UserErased", &identityv1.UserErased{UserId: erased}))

	testkit.Eventually(t, idxWait, func() bool { return !strings.Contains(savedIDs(), "s1") })
	if got := savedIDs(); got != "s3" {
		t.Errorf("saved searches after the erasure = %q, want only s3 of the other user", got)
	}
	parked := testkit.ReadAll(t, brokers, parkedTopic, 1, idxWait)
	if len(parked) != 1 || !bytes.Equal(parked[0].Value, poison) {
		t.Errorf("dead-letter records = %d, want the undecodable record", len(parked))
	}
	admin := adminClient(t, brokers)
	testkit.Eventually(t, idxWait, func() bool {
		return committedOffset(t, admin, "run-erasure-group", erasureTopic) == 2
	})
	if n := committedOffset(t, admin, "run-indexer-group", erasureTopic); n != 0 {
		t.Errorf("the index consumer group committed %d identity records, want none", n)
	}
}
