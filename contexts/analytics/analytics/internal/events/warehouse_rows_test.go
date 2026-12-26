package events_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func rowsFingerprinter(t *testing.T) *kafkax.Fingerprinter {
	t.Helper()
	fp, err := kafkax.NewFingerprinter("fp-secret")
	require.NoError(t, err)
	return fp
}

func TestARemovedFavouriteLeavesThreeFactsAndOneCurrentRow(t *testing.T) {
	w := erWriter(t)
	h := events.NewEngagementHandler(w, rowsFingerprinter(t), slog.New(slog.DiscardHandler))
	for _, fact := range []struct {
		id, typ string
		payload proto.Message
	}{
		{"evt-1", "platform.engagement.v1.FavoriteAdded", &engagementv1.FavoriteAdded{UserId: "b1", ListingId: "L1"}},
		{"evt-2", "platform.engagement.v1.FavoriteAdded", &engagementv1.FavoriteAdded{UserId: "b1", ListingId: "L2"}},
		{"evt-3", "platform.engagement.v1.FavoriteRemoved", &engagementv1.FavoriteRemoved{UserId: "b1", ListingId: "L1"}},
	} {
		require.NoError(t, h(context.Background(), consume.Record{Value: engEnvelope(t, fact.id, fact.typ, fact.payload)}))
	}

	var facts, current string
	require.NoError(t, w.DB().QueryRow(`SELECT string_agg(fact || ':' || listing_id, ' ' ORDER BY fact, listing_id) FROM engagement_facts WHERE user_id = 'b1'`).Scan(&facts))
	require.NoError(t, w.DB().QueryRow(`SELECT string_agg(listing_id, ' ') FROM favorites_current WHERE user_id = 'b1'`).Scan(&current))
	assert.Equal(t, "favorite_added:L1 favorite_added:L2 favorite_removed:L1", facts)
	assert.Equal(t, "L2", current)
}

func TestAnAiInteractionKeepsItsProvenanceInTheWarehouse(t *testing.T) {
	w := erWriter(t)
	h := events.NewBatchHandler(w, rowsFingerprinter(t), slog.New(slog.DiscardHandler))
	value := wrap(t, "platform.analytics.v1.TrackingEvent", &analyticsv1.TrackingEvent{
		EventType: analyticsv1.EventType_EVENT_TYPE_AI_INTERACTION, SessionId: "s-1",
		ImpressionId: "req-1", ModelVersion: "rules-v2",
		Properties: map[string]string{"surface": "magic_listing", "action": "shown"},
	}, &commonv1.Principal{Id: "seller-1", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER}, erAt)
	require.NoError(t, h(context.Background(), []consume.Record{{Value: value}}))

	var model, impression string
	require.NoError(t, w.DB().QueryRow(`SELECT model_version, impression_id FROM tracking_events
		WHERE event_type = 'ai_interaction' AND principal_id = 'seller-1'`).Scan(&model, &impression))
	assert.Equal(t, "rules-v2", model)
	assert.Equal(t, "req-1", impression)
}
