package payment

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// Pagination bounds for the wallet ledger list RPC.
const (
	defaultLedgerPageSize = 20
	maxLedgerPageSize     = 100
)

var (
	// ErrLedgerNotConfigured is returned when the ledger store was not wired.
	ErrLedgerNotConfigured = errors.New("wallet ledger repository not configured")
	// ErrInvalidPageToken is returned for a malformed (non-empty) pagination cursor.
	ErrInvalidPageToken = errors.New("invalid page token")
)

// GetWalletBalance returns the seller's balance = SUM(ledger.amount), split into what a
// payout may take and what is held.
func (s *Service) GetWalletBalance(ctx context.Context, sellerID string) (store.Withdrawal, error) {
	if sellerID == "" {
		return store.Withdrawal{}, errors.New("seller id is required")
	}
	if s.ledgerRepo == nil {
		return store.Withdrawal{}, ErrLedgerNotConfigured
	}
	funds, err := s.ledgerRepo.SellerFunds(ctx, []string{sellerID})
	if err != nil {
		return store.Withdrawal{}, err
	}
	return funds[sellerID], nil
}

// ListLedgerEntries returns a page of the seller's ledger entries (newest first),
// the opaque next-page cursor ("" when exhausted) and the seller's total entry count.
func (s *Service) ListLedgerEntries(
	ctx context.Context,
	sellerID string,
	cursor string,
	pageSize int32,
) ([]store.LedgerEntry, string, int64, error) {
	if sellerID == "" {
		return nil, "", 0, errors.New("seller id is required")
	}
	if s.ledgerRepo == nil {
		return nil, "", 0, ErrLedgerNotConfigured
	}

	limit := int(pageSize)
	if limit <= 0 {
		limit = defaultLedgerPageSize
	}
	if limit > maxLedgerPageSize {
		limit = maxLedgerPageSize
	}

	offset, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", 0, err
	}

	entries, total, err := s.ledgerRepo.ListEntries(ctx, sellerID, offset, limit)
	if err != nil {
		return nil, "", 0, err
	}

	var next string
	if int64(offset+len(entries)) < total {
		next = encodeCursor(offset + len(entries))
	}
	return entries, next, total, nil
}

// CreditWallet records an unreferenced COMPLETED credit ledger entry for a seller.
// Test seeding only: the settlement credit is CreditSettlement (referenced, idempotent),
// and the Postgres store refuses an unreferenced ORDER_SETTLEMENT.
func (s *Service) CreditWallet(
	ctx context.Context,
	sellerID string,
	amount int64,
	entryType string,
) (store.LedgerEntry, error) {
	if sellerID == "" {
		return store.LedgerEntry{}, errors.New("seller id is required")
	}
	if amount <= 0 {
		return store.LedgerEntry{}, store.ErrInvalidAmount
	}
	if s.ledgerRepo == nil {
		return store.LedgerEntry{}, ErrLedgerNotConfigured
	}
	if entryType == "" {
		entryType = store.LedgerTypeOrderSettlement
	}
	return s.ledgerRepo.AppendEntry(ctx, store.LedgerEntry{
		SellerID: sellerID,
		Type:     entryType,
		Amount:   amount, // credit
		Status:   store.LedgerStatusCompleted,
	})
}

// ── Opaque offset cursor ─────────────────────────────────────────────

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(offset)))
}

func decodeCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, ErrInvalidPageToken
	}
	s, ok := strings.CutPrefix(string(raw), "o:")
	if !ok {
		return 0, ErrInvalidPageToken
	}
	offset, err := strconv.Atoi(s)
	if err != nil || offset < 0 {
		return 0, ErrInvalidPageToken
	}
	return offset, nil
}
