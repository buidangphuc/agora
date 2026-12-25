package payment

import (
	"errors"
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/upstream"
)

var (
	ErrOrderNotFound = errors.New("order not found for payment")
	// ErrOrderServiceUnavailable: the order service could not be reached to resolve the order.
	ErrOrderServiceUnavailable = errors.New("order service unavailable")
	ErrInvalidOrderState       = errors.New("order is not in pending state")
	ErrOrderNotAwaitingPayment = errors.New("order is not awaiting payment")
	ErrPaymentMethodDisabled   = errors.New("the payment method of the order is not served")
	ErrNotOrderBuyer           = errors.New("caller is not the buyer of this order")
	ErrTransactionNotFound     = store.ErrTransactionNotFound
	ErrPayoutNotFound          = store.ErrPayoutNotFound
	ErrInsufficientBalance     = store.ErrInsufficientBalance
	ErrInvalidAmount           = store.ErrInvalidAmount
	ErrUnknownBank             = errors.New("bank_code is not a supported bank")
	ErrInvalidPayoutKey        = errors.New("idempotency_key is required: 1-64 characters of [A-Za-z0-9._:-]")
	ErrPayoutNotResolvable     = store.ErrPayoutNotResolvable
	ErrInvalidPayoutOutcome    = store.ErrInvalidPayoutOutcome
	ErrResolutionReasonTooLong = errors.New("reason must be at most 200 characters")
	ErrFeeReferenceConflict    = store.ErrFeeReferenceConflict
	ErrPayoutKeyConflict       = store.ErrPayoutKeyConflict
	ErrPayoutEntryMissing      = store.ErrPayoutEntryMissing
	ErrSellerBalanceShort      = store.ErrSellerBalanceShort
	ErrInvalidRefund           = errors.New("cannot refund unpaid or already refunded transaction")
	// ErrPaymentRefunded: a (partially) refunded payment can never be paid again;
	// re-settling it would reopen it to further refunds of money already returned.
	ErrPaymentRefunded = errors.New("payment has been refunded; it cannot be paid again")
	// ErrPaymentCancelled: the transaction's order was cancelled unpaid; it cannot be paid.
	ErrPaymentCancelled = errors.New("payment cancelled")
	// ErrExceedsRemainder: a refund above the payment's refundable remainder.
	ErrExceedsRemainder = store.ErrExceedsRemainder
	// ErrRefundIDConflict: the refund id was already used for another payment or amount.
	ErrRefundIDConflict = store.ErrRefundIDConflict
	// ErrInvalidRefundID: the refund id is missing or not 1-64 of [A-Za-z0-9._:-].
	ErrInvalidRefundID = errors.New("refund_id is required: 1-64 characters of [A-Za-z0-9._:-]")
	// ErrNotSettled: the order has no PAID/REFUNDED payment to credit or refund.
	ErrNotSettled = store.ErrNotSettled
	// ErrFundsOnHold: the payout is within the balance but the proceeds are still in
	// the refund hold window (errors.As gives *store.FundsOnHoldError).
	ErrFundsOnHold = store.ErrFundsOnHold
	// ErrSettlementNotConfigured: no SettlementLedger was wired.
	ErrSettlementNotConfigured = errors.New("settlement ledger not configured")
)

type Service struct {
	paymentRepo store.PaymentRepository
	walletRepo  store.WalletRepository
	ledgerRepo  store.LedgerRepository
	orderClient upstream.OrderClient
	txWriter    store.PaymentTxWriter
	attempts    store.AttemptStore
	settle      store.SettlementLedger
	provider    Provider
	logger      *slog.Logger
	// holdWindow is the payout hold-back window (0 = off); now is the clock it is
	// measured against (injectable for tests).
	holdWindow time.Duration
	xuReview   xuReview
	now        func() time.Time
	commission int64
	checkAfter time.Duration
	refundBase time.Duration
	refundMax  time.Duration
}

type Option func(*Service)

func WithPayoutHold(window time.Duration) Option {
	return func(s *Service) { s.holdWindow = window }
}

func WithCommissionRate(bps int64) Option {
	return func(s *Service) { s.commission = bps }
}

func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

func WithProvider(p Provider) Option {
	return func(s *Service) { s.provider = p }
}

func WithStatusCheckAfter(d time.Duration) Option {
	return func(s *Service) { s.checkAfter = d }
}

func WithRefundWaits(first, longest time.Duration) Option {
	return func(s *Service) { s.refundBase, s.refundMax = first, longest }
}

func NewService(
	paymentRepo store.PaymentRepository,
	walletRepo store.WalletRepository,
	orderClient upstream.OrderClient,
	logger *slog.Logger,
	txWriter store.PaymentTxWriter,
	attempts store.AttemptStore,
	ledgerRepo store.LedgerRepository,
	settle store.SettlementLedger,
	opts ...Option,
) (*Service, error) {
	switch {
	case paymentRepo == nil:
		return nil, errors.New("payment service: payment repository is required")
	case walletRepo == nil:
		return nil, errors.New("payment service: wallet repository is required")
	case orderClient == nil:
		return nil, errors.New("payment service: order client is required")
	case txWriter == nil:
		return nil, errors.New("payment service: transaction writer is required")
	case attempts == nil:
		return nil, errors.New("payment service: attempt store is required")
	case ledgerRepo == nil:
		return nil, errors.New("payment service: ledger repository is required")
	case settle == nil:
		return nil, errors.New("payment service: settlement ledger is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		paymentRepo: paymentRepo,
		walletRepo:  walletRepo,
		orderClient: orderClient,
		txWriter:    txWriter,
		attempts:    attempts,
		ledgerRepo:  ledgerRepo,
		settle:      settle,
		provider:    liveProvider{},
		logger:      logger,
		now:         time.Now,
		checkAfter:  defaultCheckAfter,
		refundBase:  defaultRefundWait,
		refundMax:   defaultLongestRefundWait,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}
