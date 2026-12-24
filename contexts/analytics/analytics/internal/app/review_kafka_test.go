package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func kafkaAdmin(t *testing.T, brokers string) *kadm.Client {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return kadm.NewClient(client)
}

func createTopic(t *testing.T, admin *kadm.Client, topic string) {
	t.Helper()
	_, err := admin.CreateTopic(context.Background(), 1, 1, nil, topic)
	require.NoError(t, err)
}

func recordCount(t *testing.T, admin *kadm.Client, topic string) int64 {
	t.Helper()
	ends, err := admin.ListEndOffsets(context.Background(), topic)
	require.NoError(t, err)
	end, ok := ends.Lookup(topic, 0)
	require.True(t, ok)
	require.NoError(t, end.Err)
	return end.Offset
}

func factRows(t *testing.T, w *duckdb.Writer, where string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, w.DB().QueryRow("SELECT count(*) FROM engagement_facts WHERE "+where, args...).Scan(&n))
	return n
}

func TestReviewCreatedAndHiddenReachTheWarehouse(t *testing.T) {
	brokers := testkit.Redpanda(t)
	w := erasureWarehouse(t)
	s := baseSettings(t, brokers, nil)
	admin := kafkaAdmin(t, brokers)
	createTopic(t, admin, s.Engagement.DLQTopic)

	hiddenAt := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	created := marshal(t, &engagementv1.ReviewCreated{ReviewId: "rev-1", UserId: "user-1", ListingId: "lst-1", SellerId: "seller-1", Rating: 4})
	hidden := marshal(t, &engagementv1.ReviewHidden{ReviewId: "rev-1", ListingId: "lst-1", HiddenAt: timestamppb.New(hiddenAt)})
	produce(t, brokers, s.Engagement.EventsTopic,
		&kgo.Record{Key: []byte("lst-1"), Value: envelope(t, "evt-created", "platform.engagement.v1.ReviewCreated", "user-1", created)},
		&kgo.Record{Key: []byte("lst-1"), Value: envelope(t, "evt-hidden", "platform.engagement.v1.ReviewHidden", "moderator-1", hidden)},
	)
	p := startProc(t, app.RunConsumer, s)

	testkit.Eventually(t, dlqWait, func() bool {
		return factRows(t, w, "review_id = 'rev-1'")+int(recordCount(t, admin, s.Engagement.DLQTopic)) >= 2
	})
	assert.Zero(t, recordCount(t, admin, s.Engagement.DLQTopic))
	assert.Equal(t, 1, factRows(t, w, "event_id = 'evt-created' AND fact = 'review_created' AND review_id = 'rev-1' AND listing_id = 'lst-1' AND rating = 4"))
	assert.Equal(t, 1, factRows(t, w, "event_id = 'evt-hidden' AND fact = 'review_hidden' AND review_id = 'rev-1' AND listing_id = 'lst-1' AND occurred_at = ?", hiddenAt))
	p.stopAndWait(t)
}
