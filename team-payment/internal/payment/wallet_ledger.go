package payment

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/buidangphuc/team-payment/internal/store"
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
	// ErrInvalidWalletPayoutKey is returned for a missing or malformed wallet payout idempotency key.
	ErrInvalidWalletPayoutKey = errors.New("idempotency key must be 1-64 characters of [A-Za-z0-9._:-]")
)

var walletPayoutKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// ValidWalletPayoutKey reports whether key is an acceptable wallet payout idempotency key.
func ValidWalletPayoutKey(key string) bool {
	return walletPayoutKeyPattern.MatchString(key)
}

func walletPayoutReference(sellerID, key string) string {
	sum := sha256.Sum256([]byte(sellerID + "\x00" + key))
	return "wp:" + hex.EncodeToString(sum[:])
}

// GetWalletBalance returns the seller's mock wallet balance = SUM(ledger.amount).
func (s *Service) GetWalletBalance(ctx context.Context, sellerID string) (int64, error) {
	if sellerID == "" {
		return 0, errors.New("seller id is required")
	}
	if s.ledgerRepo == nil {
		return 0, ErrLedgerNotConfigured
	}
	return s.ledgerRepo.Balance(ctx, sellerID)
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

// RequestWalletPayout books a MOCK payout as a PENDING debit ledger entry (no real
// money moves). The debit reduces the seller's balance immediately (balance = sum of
// ledger). Rejects non-positive amounts, payouts exceeding the current balance
// (ErrInsufficientBalance) and payouts exceeding the withdrawable amount, i.e. proceeds
// still inside the refund hold window (*store.FundsOnHoldError).
func (s *Service) RequestWalletPayout(
	ctx context.Context,
	sellerID string,
	amount int64,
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

	// Balance check and debit are one atomic repository step: a separate
	// Balance-then-Append let concurrent payouts each pass the check and overdraw.
	// The hold (design D7) is checked inside the same seller-locked step.
	return s.ledgerRepo.AppendDebit(ctx, store.LedgerEntry{
		SellerID: sellerID,
		Type:     store.LedgerTypePayout,
		Amount:   -amount, // debit
		Status:   store.LedgerStatusPending,
	}, store.Holdback{Window: s.holdWindow, Now: s.now()})
}

// RequestWalletPayoutOnce is RequestWalletPayout made idempotent on (seller, key): a repeated
// key returns the first ledger entry and debits once, whatever the balance is by then; the same
// key with another amount fails with store.ErrFeeReferenceConflict.
func (s *Service) RequestWalletPayoutOnce(
	ctx context.Context,
	sellerID string,
	key string,
	amount int64,
) (store.LedgerEntry, error) {
	if sellerID == "" {
		return store.LedgerEntry{}, errors.New("seller id is required")
	}
	if !ValidWalletPayoutKey(key) {
		return store.LedgerEntry{}, ErrInvalidWalletPayoutKey
	}
	if amount <= 0 {
		return store.LedgerEntry{}, store.ErrInvalidAmount
	}
	if s.ledgerRepo == nil {
		return store.LedgerEntry{}, ErrLedgerNotConfigured
	}
	entry, _, err := s.ledgerRepo.AppendDebitOnce(ctx, store.LedgerEntry{
		SellerID:    sellerID,
		Type:        store.LedgerTypePayout,
		Amount:      -amount,
		Status:      store.LedgerStatusPending,
		ReferenceID: walletPayoutReference(sellerID, key),
	}, store.Holdback{Window: s.holdWindow, Now: s.now()})
	return entry, err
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
