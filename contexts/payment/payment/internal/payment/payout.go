package payment

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// ── Seller Wallet & Payout ───────────────────────────────────────────

// walletCurrency is the only currency the wallet ledger is kept in.
const walletCurrency = "VND"

// GetSellerWallet returns the seller's wallet view. The balance is the wallet
// ledger's SUM(amount): the ledger is the single source of truth for seller money.
func (s *Service) GetSellerWallet(ctx context.Context, sellerID string) (store.SellerWallet, error) {
	if sellerID == "" {
		return store.SellerWallet{}, errors.New("seller id is required")
	}
	if s.ledgerRepo == nil {
		return store.SellerWallet{}, ErrLedgerNotConfigured
	}
	balance, err := s.ledgerRepo.Balance(ctx, sellerID)
	if err != nil {
		return store.SellerWallet{}, err
	}
	return store.SellerWallet{
		ID:        sellerID,
		SellerID:  sellerID,
		Balance:   balance,
		Currency:  walletCurrency,
		UpdatedAt: time.Now(),
	}, nil
}

var (
	ErrPayoutNotFound       = store.ErrPayoutNotFound
	ErrUnknownBank          = errors.New("bank_code is not a supported bank")
	ErrInvalidPayoutKey     = errors.New("idempotency_key is required: 1-64 characters of [A-Za-z0-9._:-]")
	ErrPayoutStateChanged   = store.ErrPayoutStateChanged
	ErrInvalidPayoutOutcome = store.ErrInvalidPayoutOutcome
	ErrPayoutKeyConflict    = store.ErrPayoutKeyConflict
	ErrPayoutEntryMissing   = store.ErrPayoutEntryMissing
	ErrSellerBalanceShort   = store.ErrSellerBalanceShort
	ErrSellerBanned         = store.ErrSellerBanned
	// ErrFundsOnHold: the payout is within the balance but its orders can still be returned.
	ErrFundsOnHold = store.ErrFundsOnHold
)

func ValidPayoutKey(key string) bool { return ValidRefundID(key) }

func (s *Service) RequestPayout(
	ctx context.Context,
	sellerID string,
	amount int64,
	bankCode string,
	accountNumber string,
	accountName string,
	idempotencyKey string,
) (store.PayoutRequest, error) {
	if sellerID == "" {
		return store.PayoutRequest{}, errors.New("seller id is required")
	}
	if !ValidPayoutKey(idempotencyKey) {
		return store.PayoutRequest{}, ErrInvalidPayoutKey
	}
	if amount <= 0 {
		return store.PayoutRequest{}, ErrInvalidAmount
	}
	if bankCode == "" || accountNumber == "" || accountName == "" {
		return store.PayoutRequest{}, errors.New("bank code, account number, and account name are required")
	}
	if !KnownBank(bankCode) {
		return store.PayoutRequest{}, ErrUnknownBank
	}
	if s.walletRepo == nil {
		return store.PayoutRequest{}, errors.New("wallet repository not configured")
	}
	if s.ledgerRepo == nil {
		return store.PayoutRequest{}, ErrLedgerNotConfigured
	}
	return s.walletRepo.RequestPayoutTx(ctx, store.PayoutRequest{
		SellerID:       sellerID,
		Amount:         amount,
		BankCode:       bankCode,
		AccountNumber:  accountNumber,
		AccountName:    accountName,
		IdempotencyKey: idempotencyKey,
	})
}

func (s *Service) ResolvePayout(ctx context.Context, payoutID string, d store.PayoutDecision) (store.PayoutResolution, error) {
	if payoutID == "" {
		return store.PayoutResolution{}, ErrPayoutNotFound
	}
	if s.walletRepo == nil {
		return store.PayoutResolution{}, errors.New("wallet repository not configured")
	}
	if s.ledgerRepo == nil {
		return store.PayoutResolution{}, ErrLedgerNotConfigured
	}
	if d.Outcome == paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED {
		code, err := newTransferCode()
		if err != nil {
			return store.PayoutResolution{}, err
		}
		d.TransferCode = code
	}
	return s.walletRepo.ResolvePayoutTx(ctx, payoutID, d)
}

const transferAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func newTransferCode() (string, error) {
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("draw a transfer code: %w", err)
	}
	for i, b := range random {
		random[i] = transferAlphabet[int(b)%len(transferAlphabet)]
	}
	return "AGR" + string(random), nil
}

func (s *Service) ListPayoutHistory(ctx context.Context, sellerID string) ([]store.PayoutRequest, error) {
	if sellerID == "" {
		return nil, errors.New("seller id is required")
	}
	if s.walletRepo == nil {
		return nil, errors.New("wallet repository not configured")
	}
	return s.walletRepo.ListPayoutRequestsBySellerID(ctx, sellerID)
}
