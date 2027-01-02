package engagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

var (
	ErrEmptyDisputeID       = errors.New("dispute_id is required")
	ErrEmptyOrderID         = errors.New("order_id is required")
	ErrEmptyClaimantID      = errors.New("claimant_id is required")
	ErrInvalidDisputeStatus = errors.New("invalid dispute status")
	ErrDisputeClosed        = errors.New("dispute is already closed")
	ErrInvalidTransition    = errors.New("invalid dispute status transition")
	ErrRulingRequired       = errors.New("ruling is required to resolve a return-linked dispute")
	ErrRulingNotAllowed     = errors.New("ruling is only allowed when resolving")
	ErrResolutionTooLong    = errors.New("resolution must be at most 1000 characters")
	ErrAwardInvalid         = errors.New("awarded_value is outside what can be awarded")
)

type AwardError struct {
	Limit int64
	Fixed bool
}

func (e *AwardError) Error() string { return ErrAwardInvalid.Error() }

func (e *AwardError) Unwrap() error { return ErrAwardInvalid }

func awardAccepted(d store.Dispute, value int64) bool {
	if d.Status != store.DisputeStatusResolved || d.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR {
		return value == 0
	}
	if d.AwardFixed {
		return value > 0 && value == d.AwardLimit
	}
	return value > 0 && value <= d.AwardLimit
}

type DisputeHolds interface {
	OpenDisputeHold(ctx context.Context, returnID, orderID, disputeID, buyerID string) (sellerID string, awardLimit int64, awardFixed bool, err error)
}

const disputeWriteTimeout = 2 * time.Second

type DisputeService struct {
	pictures *Pictures
	repo     store.DisputeRepository
	holds    DisputeHolds
	gate     *auditx.Gate
	logger   *slog.Logger
}

func (s *DisputeService) WithPictures(p *Pictures) *DisputeService {
	s.pictures = p
	return s
}

func NewDisputeService(repo store.DisputeRepository, holds DisputeHolds, gate *auditx.Gate, logger *slog.Logger) *DisputeService {
	if logger == nil {
		logger = slog.Default()
	}
	return &DisputeService{repo: repo, holds: holds, gate: gate, logger: logger}
}

func (s *DisputeService) CreateDispute(ctx context.Context, in DisputeInput) (store.Dispute, error) {
	in, err := CheckDispute(in)
	if err != nil {
		return store.Dispute{}, err
	}
	if in.BuyerID == "" {
		return store.Dispute{}, ErrEmptyClaimantID
	}
	open, err := s.repo.HasOpenDispute(ctx, in.ReturnID, in.BuyerID)
	if err != nil {
		return store.Dispute{}, fmt.Errorf("create dispute: %w", err)
	}
	if open {
		return store.Dispute{}, store.ErrOpenDisputeExists
	}

	if err := s.pictures.Check(ctx, in.BuyerID, store.UploadPurposeEvidence, in.EvidenceURLs); err != nil {
		return store.Dispute{}, err
	}

	id := uuid.NewString()
	own := context.WithoutCancel(ctx)
	sellerID, limit, fixed, err := s.holds.OpenDisputeHold(own, in.ReturnID, in.OrderID, id, in.BuyerID)
	if err != nil {
		return store.Dispute{}, fmt.Errorf("hold the money: %w", err)
	}

	write, cancel := context.WithTimeout(own, disputeWriteTimeout)
	defer cancel()
	saved, err := s.repo.CreateDispute(write, store.Dispute{
		ID:           id,
		OrderID:      in.OrderID,
		ClaimantID:   in.BuyerID,
		DefendantID:  sellerID,
		ReasonCode:   code(in.ReasonCode),
		Reason:       in.Reason,
		ReturnID:     in.ReturnID,
		EvidenceURLs: in.EvidenceURLs,
		Status:       store.DisputeStatusOpen,
		AwardLimit:   limit,
		AwardFixed:   fixed,
	})
	if err != nil {
		if !errors.Is(err, store.ErrOpenDisputeExists) {
			s.logger.ErrorContext(ctx, "the dispute is not stored, its hold stays open",
				"return_id", in.ReturnID, "dispute_id", id)
		}
		return store.Dispute{}, fmt.Errorf("create dispute: %w", err)
	}
	return saved, nil
}

func (s *DisputeService) GetDispute(ctx context.Context, id string) (store.Dispute, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return store.Dispute{}, ErrEmptyDisputeID
	}
	return s.repo.GetDispute(ctx, id)
}

func (s *DisputeService) ListOrderDisputes(ctx context.Context, orderID string) ([]store.Dispute, error) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return nil, ErrEmptyOrderID
	}
	return s.repo.ListByOrder(ctx, orderID)
}

func (s *DisputeService) ListDisputes(
	ctx context.Context,
	userID string,
	status store.DisputeStatus,
	pageSize int,
	cursor string,
) ([]store.Dispute, string, error) {
	if userID != "" {
		return s.repo.ListByUser(ctx, userID, status, pageSize, cursor)
	}
	return s.repo.ListByStatus(ctx, status, pageSize, cursor)
}

func allowedTransition(from, to store.DisputeStatus) bool {
	switch from {
	case store.DisputeStatusOpen:
		return to == store.DisputeStatusInvestigating || to == store.DisputeStatusRejected
	case store.DisputeStatusInvestigating:
		return to == store.DisputeStatusInvestigating ||
			to == store.DisputeStatusResolved ||
			to == store.DisputeStatusRejected
	}
	return false
}

func rulingLabel(r engagementv1.DisputeRuling) string {
	if label := enumtext.Of(r); label != "" || r == engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED {
		return label
	}
	return r.String()
}

func (s *DisputeService) ResolveDispute(
	ctx context.Context,
	actorID string,
	id string,
	status store.DisputeStatus,
	ruling engagementv1.DisputeRuling,
	awardedValue int64,
	resolution string,
) (store.Dispute, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return store.Dispute{}, ErrEmptyDisputeID
	}

	switch status {
	case store.DisputeStatusResolved, store.DisputeStatusRejected, store.DisputeStatusInvestigating:
	default:
		return store.Dispute{}, ErrInvalidDisputeStatus
	}

	resolution = strings.TrimSpace(resolution)
	if utf8.RuneCountInString(resolution) > MaxResolutionRunes {
		return store.Dispute{}, ErrResolutionTooLong
	}

	existing, err := s.repo.GetDispute(ctx, id)
	if err != nil {
		return store.Dispute{}, err
	}

	if existing.Status == store.DisputeStatusResolved || existing.Status == store.DisputeStatusRejected {
		return store.Dispute{}, ErrDisputeClosed
	}
	if !allowedTransition(existing.Status, status) {
		return store.Dispute{}, ErrInvalidTransition
	}
	if ruling != engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED && status != store.DisputeStatusResolved {
		return store.Dispute{}, ErrRulingNotAllowed
	}
	if status == store.DisputeStatusResolved &&
		ruling != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR &&
		ruling != engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR {
		return store.Dispute{}, ErrRulingRequired
	}

	prev := existing.Status
	existing.Status = status
	existing.Resolution = resolution
	existing.Ruling = ruling
	if !awardAccepted(existing, awardedValue) {
		return store.Dispute{}, &AwardError{Limit: existing.AwardLimit, Fixed: existing.AwardFixed}
	}
	existing.AwardedValue = awardedValue

	awarded := ""
	if ruling == engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR {
		awarded = strconv.FormatInt(awardedValue, 10)
	}

	ev := auditx.Event{
		ActorID:    actorID,
		Action:     auditx.ActionDisputeResolve,
		TargetType: auditx.TargetDispute,
		TargetID:   id,
		Metadata: map[string]string{
			"resolution":     existing.Resolution,
			"order_id":       existing.OrderID,
			"status":         strings.ToLower(string(status)),
			"ruling":         rulingLabel(ruling),
			"return_id":      existing.ReturnID,
			"awarded_value":  awarded,
			"about_user_ids": existing.ClaimantID + "," + existing.DefendantID,
		},
	}

	var updated store.Dispute
	err = s.gate.Do(ctx, ev, func(ctx context.Context) error {
		u, err := s.repo.UpdateDispute(ctx, existing, prev, actorID)
		if err != nil {
			return fmt.Errorf("update dispute: %w", err)
		}
		updated = u
		return nil
	})
	if err != nil {
		return store.Dispute{}, err
	}
	return updated, nil
}
