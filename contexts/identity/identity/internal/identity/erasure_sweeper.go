package identity

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const UserErasedEventType = "platform.identity.v1.UserErased"

const obligationCheckTimeout = 10 * time.Second

type ErasureRepository interface {
	ListDueErasures(ctx context.Context, now time.Time, after store.DueCursor, limit int) ([]store.DueErasure, error)
	EraseOne(ctx context.Context, id string, now time.Time, revoke store.EnqueueFn, enqueue store.ErasedEnqueueFn) (bool, error)
}

type ErasureSweeperConfig struct {
	Interval   time.Duration
	BatchSize  int
	SessionTTL time.Duration
}

type ErasureSweeper struct {
	repo        ErasureRepository
	obligations ObligationSource
	cfg         ErasureSweeperConfig
	logger      *slog.Logger
	now         func() time.Time
}

func NewErasureSweeper(repo ErasureRepository, obligations ObligationSource, cfg ErasureSweeperConfig, logger *slog.Logger) *ErasureSweeper {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultSweepBatchSize
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &ErasureSweeper{repo: repo, obligations: obligations, cfg: cfg, logger: logger, now: time.Now}
}

func (s *ErasureSweeper) WithClock(now func() time.Time) *ErasureSweeper {
	s.now = now
	return s
}

func erasedEvent(e store.Erasure) (store.OutboxRow, error) {
	eventID := uuid.NewString()
	payload, err := proto.Marshal(&identityv1.UserErased{
		UserId:   e.UserID,
		Roles:    e.Roles,
		ErasedAt: timestamppb.New(e.ErasedAt),
	})
	if err != nil {
		return store.OutboxRow{}, fmt.Errorf("marshal UserErased: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       UserErasedEventType,
		OccurredAt: timestamppb.New(e.ErasedAt),
		Payload:    payload,
	})
	if err != nil {
		return store.OutboxRow{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return store.OutboxRow{
		EventID:       eventID,
		AggregateType: "User",
		AggregateID:   e.UserID,
		EventType:     UserErasedEventType,
		Payload:       value,
	}, nil
}

func (s *ErasureSweeper) blocked(ctx context.Context, userID string) bool {
	cctx, cancel := context.WithTimeout(ctx, obligationCheckTimeout)
	defer cancel()
	blockers, err := deletionBlockers(cctx, s.obligations, userID)
	return err != nil || len(blockers) > 0
}

func (s *ErasureSweeper) SweepOnce(ctx context.Context, now time.Time) (store.ErasureResult, error) {
	var total store.ErasureResult
	var cursor store.DueCursor
	revoke := sessionRevokedEnqueue("", now, s.cfg.SessionTTL)
	for {
		page, err := s.repo.ListDueErasures(ctx, now, cursor, s.cfg.BatchSize)
		if err != nil {
			return total, err
		}
		for _, due := range page {
			if ctx.Err() != nil {
				return total, ctx.Err()
			}
			if s.blocked(ctx, due.ID) {
				total.Blocked++
				continue
			}
			erased, err := s.repo.EraseOne(ctx, due.ID, now, revoke, erasedEvent)
			switch {
			case err != nil:
				total.Failed++
			case erased:
				total.Erased++
			default:
				total.Skipped++
			}
		}
		if len(page) < s.cfg.BatchSize {
			return total, nil
		}
		last := page[len(page)-1]
		cursor = store.DueCursor{EraseAfter: last.EraseAfter, ID: last.ID}
	}
}

func (s *ErasureSweeper) Tick(ctx context.Context) error {
	res, err := s.SweepOnce(ctx, s.now())
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil || res.Failed > 0:
		s.logger.WarnContext(ctx, "account erasure sweep had failures; will retry",
			"accounts_erased", res.Erased, "accounts_failed", res.Failed)
	case res.Erased > 0:
		s.logger.InfoContext(ctx, "account erasure sweep done", "accounts_erased", res.Erased)
	}
	if res.Blocked > 0 {
		s.logger.InfoContext(ctx, "account erasure deferred; will retry", "accounts_deferred", res.Blocked)
	}
	return nil
}
