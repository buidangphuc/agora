package payment

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	maxRefundTries           = 10
	MaxRefundNote            = 200
	MaxBankReference         = 64
	refundsPerSweep          = 100
	refundLease              = 2 * time.Minute
	defaultRefundWait        = time.Minute
	defaultLongestRefundWait = 6 * time.Hour

	refundCodeNoAnswer   = "NO_ANSWER"
	refundCodeNoProvider = "NO_PROVIDER"
	refundCodeRefused    = "REFUSED"
)

var (
	ErrProviderRefundNotFound = store.ErrProviderRefundNotFound
	ErrRefundNotFailed        = store.ErrRefundNotFailed
	ErrRefundAlreadyPaid      = errors.New("the provider paid this refund or is still paying it")
	ErrRefundNoteRequired     = errors.New("note is required to record a payment by hand")
	ErrRefundNoteTooLong      = errors.New("note must be at most 200 characters")
	ErrBankReference          = errors.New("bank_reference must be 1 to 64 characters to record a payment by hand")
	ErrBankReferenceTaken     = store.ErrBankReferenceTaken
	ErrByHandReason           = errors.New("reason is required to record a payment by hand")
)

// RefundError is the fixed-set word for the code of a failed try; the code of a provider stays inside.
func RefundError(code string) paymentv1.ProviderRefundError {
	switch code {
	case "":
		return paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_UNSPECIFIED
	case refundCodeNoAnswer:
		return paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_NO_ANSWER
	case refundCodeNoProvider:
		return paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_NO_PROVIDER
	}
	return paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_REFUSED
}

func (s *Service) SweepRefunds(ctx context.Context) error {
	now := s.now()
	var errs []error
	for range refundsPerSweep {
		r, err := s.attempts.ClaimProviderRefund(ctx, now, now.Add(refundLease))
		if err != nil {
			errs = append(errs, err)
			break
		}
		if r == nil {
			break
		}
		if err := s.sendRefund(ctx, *r); err != nil {
			errs = append(errs, fmt.Errorf("provider refund %s: %w", r.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) sendRefund(ctx context.Context, r store.ProviderRefund) error {
	report, err := s.refundReport(ctx, r)
	if err != nil {
		s.logger.WarnContext(ctx, "provider refund got no answer", "refund_id", r.ID, "tries", r.Tries+1, "err", err)
		report = RefundReport{State: RefundRefused, ErrorCode: refundCodeNoAnswer}
		if errors.Is(err, ErrUnknownProvider) {
			report.ErrorCode = refundCodeNoProvider
		}
	}
	try := store.RefundTry{Status: store.ProviderRefundSent, ProviderRef: clip(report.ProviderRef, 128), ErrorCode: clip(report.ErrorCode, 64), Tries: r.Tries}
	switch report.State {
	case RefundPaid:
		try.Status, try.ErrorCode, try.NextTryAt = store.ProviderRefundSucceeded, "", s.now()
	case RefundPending:
		try.NextTryAt = s.now().Add(s.refundMax)
	default:
		if try.ErrorCode == "" {
			try.ErrorCode = refundCodeRefused
		}
		try.Tries++
		try.NextTryAt = s.now().Add(refundWait(try.Tries, s.refundBase, s.refundMax))
		if try.Tries >= maxRefundTries {
			try.Status = store.ProviderRefundFailed
			s.logger.ErrorContext(ctx, "provider refund failed; an admin must decide", "refund_id", r.ID, "code", try.ErrorCode)
		}
	}
	return s.attempts.SaveRefundTry(context.WithoutCancel(ctx), r.ID, try)
}

func (s *Service) refundReport(ctx context.Context, r store.ProviderRefund) (RefundReport, error) {
	order := RefundOrder{ID: r.ID, ProviderTxnID: r.ProviderTxnID, Amount: r.Amount}
	if r.Provider != s.provider.Name() {
		return RefundReport{}, ErrUnknownProvider
	}
	if r.Status == store.ProviderRefundSent {
		known, err := s.askRefund(ctx, order)
		if err != nil || known.State == RefundPaid || known.State == RefundPending {
			return known, err
		}
	}
	open, err := s.attempts.MarkRefundSent(ctx, r.ID)
	if err != nil {
		return RefundReport{}, err
	}
	if !open {
		return RefundReport{}, ErrRefundNotFailed
	}
	callCtx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()
	return s.provider.Refund(callCtx, order)
}

func (s *Service) askRefund(ctx context.Context, order RefundOrder) (RefundReport, error) {
	callCtx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()
	return s.provider.QueryRefund(callCtx, order)
}

func refundWait(tries int, first, longest time.Duration) time.Duration {
	wait := first
	for range tries - 1 {
		if wait >= longest {
			break
		}
		wait *= 2
	}
	return min(wait, longest)
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func (s *Service) ProviderRefund(ctx context.Context, id string) (store.ProviderRefund, error) {
	return s.attempts.GetProviderRefund(ctx, id)
}

func (s *Service) RetryProviderRefund(ctx context.Context, id, note, adminFP string) (store.ProviderRefund, error) {
	note, err := refundNote(note)
	if err != nil {
		return store.ProviderRefund{}, err
	}
	return s.attempts.DecideProviderRefund(ctx, id, store.RefundDecision{
		Status: store.ProviderRefundSent, Note: note, DecidedBy: adminFP, NextTryAt: s.now(),
	})
}

func CheckByHand(reason paymentv1.RefundByHandReason, note string) error {
	if enumtext.Of(reason) == "" {
		return ErrByHandReason
	}
	if reason == paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER && strings.TrimSpace(note) == "" {
		return ErrRefundNoteRequired
	}
	return nil
}

func (s *Service) RecordRefundPaidByHand(ctx context.Context, id, note, bankReference string, reason paymentv1.RefundByHandReason, adminFP string) (store.ProviderRefund, error) {
	note, err := refundNote(note)
	if err != nil {
		return store.ProviderRefund{}, err
	}
	if err := CheckByHand(reason, note); err != nil {
		return store.ProviderRefund{}, err
	}
	reference, err := BankReference(bankReference)
	if err != nil {
		return store.ProviderRefund{}, err
	}
	r, err := s.attempts.GetProviderRefund(ctx, id)
	if err != nil {
		return store.ProviderRefund{}, err
	}
	if r.Status != store.ProviderRefundFailed {
		return store.ProviderRefund{}, ErrRefundNotFailed
	}
	if r.Provider != s.provider.Name() {
		return store.ProviderRefund{}, fmt.Errorf("%w: %w", ErrProviderUnavailable, ErrUnknownProvider)
	}
	known, err := s.askRefund(ctx, RefundOrder{ID: r.ID, ProviderTxnID: r.ProviderTxnID, Amount: r.Amount})
	if err != nil {
		return store.ProviderRefund{}, fmt.Errorf("%w: %w", ErrProviderUnavailable, err)
	}
	decision := store.RefundDecision{DecidedBy: adminFP, NextTryAt: s.now()}
	switch known.State {
	case RefundPaid, RefundPending:
		decision.Status = store.ProviderRefundSent
		if _, err := s.attempts.DecideProviderRefund(ctx, id, decision); err != nil {
			return store.ProviderRefund{}, err
		}
		return store.ProviderRefund{}, ErrRefundAlreadyPaid
	}
	decision.Status, decision.PaidByHand, decision.Note = store.ProviderRefundSucceeded, true, note
	decision.BankReference, decision.ByHandReason = reference, reason
	return s.attempts.DecideProviderRefund(ctx, id, decision)
}

func refundNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxRefundNote {
		return "", ErrRefundNoteTooLong
	}
	return note, nil
}

// BankReference gives a bank transfer one spelling, upper case letters and digits without separators.
func BankReference(reference string) (string, error) {
	reference = strings.ToUpper(strings.Map(dropSeparator, reference))
	if reference == "" || len(reference) > MaxBankReference || strings.ContainsFunc(reference, outsideReference) {
		return "", ErrBankReference
	}
	return reference, nil
}

func dropSeparator(r rune) rune {
	if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
		return -1
	}
	return r
}

func outsideReference(r rune) bool { return (r < 'A' || r > 'Z') && (r < '0' || r > '9') }

const refundCursorPrefix = "r:"

func (s *Service) ListProviderRefunds(ctx context.Context, status store.ProviderRefundStatus, unmatchedOnly bool, orderID, cursor string, pageSize int) ([]store.ProviderRefund, string, int64, error) {
	f := store.ProviderRefundFilter{Status: status, UnmatchedOnly: unmatchedOnly, OrderID: orderID}
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		rest, ok := strings.CutPrefix(string(raw), refundCursorPrefix)
		stamp, id, found := strings.Cut(rest, ":")
		nanos, perr := strconv.ParseInt(stamp, 10, 64)
		if err != nil || !ok || !found || id == "" || perr != nil {
			return nil, "", 0, ErrInvalidPageToken
		}
		f.AfterCreated, f.AfterID = time.Unix(0, nanos), id
	}
	rows, total, err := s.attempts.ListProviderRefunds(ctx, f, pageSize+1)
	if err != nil {
		return nil, "", 0, err
	}
	next := ""
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		last := rows[pageSize-1]
		next = base64.RawURLEncoding.EncodeToString([]byte(refundCursorPrefix + strconv.FormatInt(last.CreatedAt.UnixNano(), 10) + ":" + last.ID))
	}
	return rows, next, total, nil
}
