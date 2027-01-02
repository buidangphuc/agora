package payment

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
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
	ErrPayoutMoneyIsBack    = store.ErrPayoutMoneyIsBack
	ErrPayoutAccountErased  = store.ErrPayoutAccountErased
	ErrSellerErased         = store.ErrSellerErased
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
	accountNumber, err := AccountNumber(accountNumber)
	if err != nil {
		return store.PayoutRequest{}, err
	}
	accountName, err = AccountName(accountName)
	if err != nil {
		return store.PayoutRequest{}, err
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

var (
	errPayoutOutcome      = errors.New("outcome must be APPROVED, COMPLETED, FAILED or REJECTED")
	errPayoutFailure      = errors.New("failure is required for FAILED")
	errPayoutRejectReason = errors.New("reject_reason is required for REJECTED")
	errPayoutExtraFact    = errors.New("failure and reject_reason belong to FAILED and REJECTED")
	errPayoutRelease      = errors.New("release_banned is only for APPROVED")
)

func CheckPayoutDecision(d store.PayoutDecision) error {
	var failed, refused bool
	switch d.Outcome {
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED, paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED:
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED:
		failed = true
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED:
		refused = true
	default:
		return errPayoutOutcome
	}
	switch {
	case failed && enumtext.Of(d.Failure) == "":
		return errPayoutFailure
	case refused && enumtext.Of(d.RejectReason) == "":
		return errPayoutRejectReason
	case !failed && d.Failure != 0, !refused && d.RejectReason != 0:
		return errPayoutExtraFact
	case d.ReleaseBanned && d.Outcome != paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED:
		return errPayoutRelease
	}
	return nil
}

func (s *Service) GetPayout(ctx context.Context, payoutID string) (store.PayoutRequest, error) {
	if s.walletRepo == nil {
		return store.PayoutRequest{}, errors.New("wallet repository not configured")
	}
	return s.walletRepo.GetPayoutRequest(ctx, payoutID)
}

var ErrTransferCode = errors.New("transfer_code must be AGR and 12 capital letters and digits")

var transferCodeForm = regexp.MustCompile(`^AGR[0-9A-HJKMNP-TV-Z]{12}$`)

func checkTransferCode(code string) (string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if !transferCodeForm.MatchString(code) {
		return "", ErrTransferCode
	}
	return code, nil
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

// LastPayout is the newest payout of the seller whose account can be offered again.
func (s *Service) LastPayout(ctx context.Context, sellerID string) (store.PayoutRequest, bool, error) {
	payouts, err := s.ListPayoutHistory(ctx, sellerID)
	if err != nil {
		return store.PayoutRequest{}, false, err
	}
	var last store.PayoutRequest
	for _, p := range payouts {
		if p.AccountNumber == "" || p.Status == store.PayoutStatusFailed || p.Status == store.PayoutStatusRejected {
			continue
		}
		if last.ID == "" || p.CreatedAt.After(last.CreatedAt) {
			last = p
		}
	}
	return last, last.ID != "", nil
}

// PayoutOfSeller is a payout of that seller; one of another seller is not found.
func (s *Service) PayoutOfSeller(ctx context.Context, sellerID, payoutID string) (store.PayoutRequest, error) {
	p, err := s.GetPayout(ctx, payoutID)
	if err != nil {
		return store.PayoutRequest{}, err
	}
	if p.SellerID != sellerID {
		return store.PayoutRequest{}, ErrPayoutNotFound
	}
	if p.AccountNumber == "" {
		return store.PayoutRequest{}, ErrPayoutAccountErased
	}
	return p, nil
}
