package events

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"
)

const disputeAggregate = "Dispute"

func DisputeChangedRow(ctx context.Context, c *engagementv1.DisputeChanged) (outbox.Row, error) {
	if c.GetDisputeId() == "" || c.GetOrderId() == "" || c.GetReturnId() == "" || c.GetVersion() < 1 || c.GetChangedAt() == nil {
		return outbox.Row{}, errors.New("DisputeChanged needs a dispute, an order, a return, a version and a time")
	}
	payload, err := proto.Marshal(c)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal DisputeChanged: %w", err)
	}
	id := fmt.Sprintf("dispute-changed:%s:%d", c.GetDisputeId(), c.GetVersion())
	typ := string(c.ProtoReflect().Descriptor().FullName())
	reqID := reqctx.RequestID(ctx)
	envelope, err := BuildEnvelope(id, typ, c.GetChangedAt().AsTime(), nil, reqID, payload)
	if err != nil {
		return outbox.Row{}, err
	}
	return outbox.Row{
		EventID:       id,
		AggregateType: disputeAggregate,
		AggregateID:   c.GetOrderId(),
		EventType:     typ,
		Payload:       envelope,
		RequestID:     reqID,
	}, nil
}
