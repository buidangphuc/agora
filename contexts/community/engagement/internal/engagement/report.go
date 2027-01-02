package engagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

var (
	ErrInvalidReportTarget    = errors.New("target_id must be a listing uuid")
	ErrInvalidReportReason    = errors.New("reason is unknown or not a report reason")
	ErrReportNoteTooLong      = errors.New("note must be at most 500 characters")
	ErrOwnListing             = errors.New("cannot report your own listing")
	ErrReportCapReached       = store.ErrReportCapReached
	ErrEmptyReportID          = errors.New("report_id is required")
	ErrInvalidReportStatus    = errors.New("status must be ACTIONED or DISMISSED")
	ErrResolutionNoteRequired = errors.New("resolution_note is required")
	ErrResolutionNoteTooLong  = errors.New("resolution_note must be at most 500 characters")
	ErrReportClosed           = errors.New("report is already closed")
	ErrReportNoteRequired     = errors.New("note is required with OTHER")
)

func reportable(reasonCode string) bool {
	reason, known := enumtext.Parse[listingv1.ModerationReason](reasonCode)
	return known && reason != listingv1.ModerationReason_MODERATION_REASON_DUPLICATE && reason != listingv1.ModerationReason_MODERATION_REASON_SELLER_ENFORCEMENT && reason != listingv1.ModerationReason_MODERATION_REASON_SHOP_NOT_ACTIVE
}

type ReportService struct {
	repo   store.ReportRepository
	gate   *auditx.Gate
	logger *slog.Logger
}

func NewReportService(repo store.ReportRepository, gate *auditx.Gate, logger *slog.Logger) *ReportService {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReportService{repo: repo, gate: gate, logger: logger}
}

func (s *ReportService) CreateReport(ctx context.Context, reporterID, targetID, reasonCode, note string) (store.Report, error) {
	if _, err := uuid.Parse(targetID); err != nil {
		return store.Report{}, ErrInvalidReportTarget
	}
	if !reportable(reasonCode) {
		return store.Report{}, ErrInvalidReportReason
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxReportNoteRunes {
		return store.Report{}, ErrReportNoteTooLong
	}
	if reasonCode == enumtext.Of(listingv1.ModerationReason_MODERATION_REASON_OTHER) && note == "" {
		return store.Report{}, ErrReportNoteRequired
	}
	own, err := s.repo.HasSellerListing(ctx, reporterID, targetID)
	if err != nil {
		return store.Report{}, fmt.Errorf("check listing owner: %w", err)
	}
	if own {
		return store.Report{}, ErrOwnListing
	}
	n, err := s.repo.CountOpenByReporter(ctx, reporterID)
	if err != nil {
		return store.Report{}, fmt.Errorf("count open reports: %w", err)
	}
	if n >= store.MaxOpenReports {
		// A re-report of an already open pair is exempt from the cap.
		open, _, err := s.repo.ListReports(ctx, store.ReportStatusOpen, targetID, 0, 1000)
		if err != nil {
			return store.Report{}, fmt.Errorf("list open reports: %w", err)
		}
		for _, r := range open {
			if r.ReporterID == reporterID {
				return r, nil
			}
		}
		return store.Report{}, ErrReportCapReached
	}
	got, err := s.repo.CreateReport(ctx, store.Report{
		TargetType: store.ReportTargetListing, TargetID: targetID, ReasonCode: reasonCode, Note: note, ReporterID: reporterID,
	})
	if err != nil {
		return store.Report{}, fmt.Errorf("create report: %w", err)
	}
	return got, nil
}

func (s *ReportService) ResolveReport(ctx context.Context, adminID, id string, status store.ReportStatus, note string) (store.Report, error) {
	if id == "" {
		return store.Report{}, ErrEmptyReportID
	}
	if status != store.ReportStatusActioned && status != store.ReportStatusDismissed {
		return store.Report{}, ErrInvalidReportStatus
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return store.Report{}, ErrResolutionNoteRequired
	}
	if utf8.RuneCountInString(note) > MaxReportNoteRunes {
		return store.Report{}, ErrResolutionNoteTooLong
	}
	existing, err := s.repo.GetReport(ctx, id)
	if err != nil {
		return store.Report{}, err
	}
	if existing.Status == store.ReportStatusActioned || existing.Status == store.ReportStatusDismissed {
		return store.Report{}, ErrReportClosed
	}
	sellers, err := s.repo.SellersOfListing(ctx, existing.TargetID)
	if err != nil {
		return store.Report{}, fmt.Errorf("sellers of the listing: %w", err)
	}
	err = s.gate.Do(ctx, auditx.Event{
		ActorID:    adminID,
		Action:     auditx.ActionReportResolve,
		TargetType: auditx.TargetReport,
		TargetID:   id,
		Metadata: map[string]string{
			"status": string(status), "listing_id": existing.TargetID, "resolution_note": note,
			"about_user_ids": strings.Join(sellers, ","), auditx.MetadataErasureReporterID: existing.ReporterID,
		},
	}, func(ctx context.Context) error {
		ok, err := s.repo.CloseReport(ctx, id, adminID, status, note)
		if err != nil {
			return fmt.Errorf("close report: %w", err)
		}
		if !ok {
			return ErrReportClosed
		}
		return nil
	})
	if err != nil {
		return store.Report{}, err
	}
	got, err := s.repo.GetReport(ctx, id)
	if err != nil {
		return store.Report{}, fmt.Errorf("reload report: %w", err)
	}
	return got, nil
}

// ListReports passes through to the repository (status "" and targetID "" mean any).
func (s *ReportService) ListReports(ctx context.Context, status store.ReportStatus, targetID string, offset, limit int) ([]store.Report, int64, error) {
	return s.repo.ListReports(ctx, status, targetID, offset, limit)
}
