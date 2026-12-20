package payment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"

	orderv1 "github.com/buidangphuc/team-payment/generated/platform/order/v1"
	paymentv1 "github.com/buidangphuc/team-payment/generated/platform/payment/v1"
	"github.com/buidangphuc/team-payment/internal/events"
	"github.com/buidangphuc/team-payment/internal/store"
	"github.com/buidangphuc/team-payment/internal/upstream"
)

var (
	ErrOrderNotFound = errors.New("order not found for payment")
	// ErrOrderServiceUnavailable: team-order could not be reached to resolve the order.
	ErrOrderServiceUnavailable = errors.New("order service unavailable")
	ErrInvalidOrderState       = errors.New("order is not in pending state")
	ErrOrderNotAwaitingPayment = errors.New("order is not awaiting payment")
	ErrNotOrderBuyer           = errors.New("caller is not the buyer of this order")
	ErrTransactionNotFound     = store.ErrTransactionNotFound
	ErrPayoutNotFound          = store.ErrPayoutNotFound
	ErrInsufficientBalance     = store.ErrInsufficientBalance
	ErrInvalidAmount           = store.ErrInvalidAmount
	ErrInvalidPayoutKey        = errors.New("idempotency_key is required: 1-64 characters of [A-Za-z0-9._:-]")
	ErrPayoutNotResolvable     = store.ErrPayoutNotResolvable
	ErrInvalidPayoutOutcome    = store.ErrInvalidPayoutOutcome
	ErrResolutionReasonTooLong = errors.New("reason must be at most 200 characters")
	ErrFeeReferenceConflict    = store.ErrFeeReferenceConflict
	ErrPayoutKeyConflict       = store.ErrPayoutKeyConflict
	ErrPayoutEntryMissing      = store.ErrPayoutEntryMissing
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
	settle      store.SettlementLedger
	provider    Provider
	logger      *slog.Logger
	// holdWindow is the payout hold-back window (0 = off); now is the clock it is
	// measured against (injectable for tests).
	holdWindow time.Duration
	now        func() time.Time
	commission int64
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

func NewService(
	paymentRepo store.PaymentRepository,
	walletRepo store.WalletRepository,
	orderClient upstream.OrderClient,
	logger *slog.Logger,
	txWriter store.PaymentTxWriter,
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
		ledgerRepo:  ledgerRepo,
		settle:      settle,
		provider:    liveProvider{},
		logger:      logger,
		now:         time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// ── Payment Processing ───────────────────────────────────────────────

func (s *Service) CreatePayment(
	ctx context.Context,
	orderID string,
	callerID string,
	method store.PaymentMethod,
) (store.PaymentTransaction, string, error) {
	if orderID == "" {
		return store.PaymentTransaction{}, "", errors.New("order id is required")
	}

	// 1. Fetch order details from team-order
	orderResp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		return store.PaymentTransaction{}, "", fmt.Errorf("%w: %w", ErrOrderNotFound, err)
	}
	order := orderResp.GetOrder()
	if order == nil {
		return store.PaymentTransaction{}, "", ErrOrderNotFound
	}
	// Only the order's buyer may open a payment for it. The transaction's buyer is
	// the order's buyer as reported by team-order, never the request's claim.
	buyerID := order.GetBuyerId()
	if buyerID == "" || buyerID != callerID {
		return store.PaymentTransaction{}, "", ErrNotOrderBuyer
	}
	if order.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_PENDING {
		return store.PaymentTransaction{}, "", ErrInvalidOrderState
	}

	// 2. Check if a transaction already exists for this order
	paymentURL := fmt.Sprintf("/checkout/pay/%s", orderID)
	existing, err := s.paymentRepo.GetTransactionByOrderID(ctx, orderID)
	switch {
	case err == nil:
		return existing, paymentURL, nil
	case !errors.Is(err, store.ErrTransactionNotFound):
		return store.PaymentTransaction{}, "", fmt.Errorf("lookup transaction: %w", err)
	}

	// 3. Create a new pending transaction
	tx := store.PaymentTransaction{
		OrderID:  orderID,
		BuyerID:  buyerID,
		Amount:   order.GetTotalAmount(),
		Currency: order.GetCurrency(),
		Method:   method,
		Status:   store.PaymentStatusPending,
	}

	saved, err := s.paymentRepo.CreateTransaction(ctx, tx)
	if err != nil {
		return store.PaymentTransaction{}, "", fmt.Errorf("create transaction: %w", err)
	}

	return saved, paymentURL, nil
}

// GetPayment returns the transaction by id or by order id, with its refunds.
func (s *Service) GetPayment(ctx context.Context, id string, orderID string) (store.PaymentTransaction, error) {
	var (
		tx  store.PaymentTransaction
		err error
	)
	switch {
	case id != "":
		tx, err = s.paymentRepo.GetTransaction(ctx, id)
	case orderID != "":
		tx, err = s.paymentRepo.GetTransactionByOrderID(ctx, orderID)
	default:
		return store.PaymentTransaction{}, errors.New("transaction id or order id required")
	}
	if err != nil {
		return store.PaymentTransaction{}, err
	}
	return s.withRefunds(ctx, tx)
}

// withRefunds attaches the payment's refunds, oldest first (none without a settlement
// ledger).
func (s *Service) withRefunds(ctx context.Context, tx store.PaymentTransaction) (store.PaymentTransaction, error) {
	if s.settle == nil || tx.ID == "" {
		return tx, nil
	}
	refunds, err := s.settle.ListRefunds(ctx, tx.ID)
	if err != nil {
		return store.PaymentTransaction{}, fmt.Errorf("list refunds: %w", err)
	}
	tx.Refunds = refunds
	return tx, nil
}

func (s *Service) MockSettlementEnabled() bool {
	_, live := s.provider.(liveProvider)
	return !live
}

func (s *Service) ProcessMockPayment(
	ctx context.Context,
	transactionID string,
	simulateSuccess bool,
) (store.PaymentTransaction, bool, string, error) {
	tx, err := s.paymentRepo.GetTransaction(ctx, transactionID)
	if err != nil {
		return store.PaymentTransaction{}, false, "", ErrTransactionNotFound
	}

	if tx.Status == store.PaymentStatusPaid {
		return tx, true, "Đơn hàng đã được thanh toán trước đó", nil
	}
	// Only PENDING or FAILED may be (re)settled. This early check gives the clear
	// error; the writes below are a compare-and-set from PENDING/FAILED, so a racing
	// call that settled (and maybe refunded) meanwhile is caught there too.
	if tx.Status == store.PaymentStatusCancelled {
		return store.PaymentTransaction{}, false, "", ErrPaymentCancelled
	}
	if tx.Status == store.PaymentStatusRefunded || tx.Status == store.PaymentStatusPartiallyRefunded {
		return store.PaymentTransaction{}, false, "", ErrPaymentRefunded
	}

	outcome, err := s.provider.Settle(ctx, tx, simulateSuccess)
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}

	if outcome.Paid {
		// Fail closed: re-read the order before settling; a cancelled order is voided,
		// an unreachable team-order settles nothing.
		resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: tx.OrderID})
		if err != nil {
			switch status.Code(err) {
			case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
				return store.PaymentTransaction{}, false, "", fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
			}
			return store.PaymentTransaction{}, false, "", fmt.Errorf("%w: %w", ErrOrderNotFound, err)
		}
		if resp.GetOrder().GetStatus() == orderv1.OrderStatus_ORDER_STATUS_CANCELLED {
			if err := s.VoidCancelledOrder(ctx, tx.OrderID); err != nil {
				return store.PaymentTransaction{}, false, "", err
			}
			return store.PaymentTransaction{}, false, "", ErrPaymentCancelled
		}
		if resp.GetOrder().GetStatus() != orderv1.OrderStatus_ORDER_STATUS_PENDING {
			if paid, ok, msg, rerr := s.lostSettleRace(ctx, tx.ID); rerr == nil && ok {
				return paid, true, msg, nil
			}
			return store.PaymentTransaction{}, false, "", ErrOrderNotAwaitingPayment
		}
		providerRef := outcome.ProviderReference

		// AD4 (SA-H3): settle is event-carried, not a synchronous RPC. Write
		// payment=PAID and a PaymentSettled outbox row in ONE transaction; the
		// relayer publishes to "payment.events" and team-order consumes it. The
		// old fire-and-forget order.UpdateOrderStatus call is intentionally gone.
		updated, err := s.settlePaid(ctx, tx, providerRef)
		if errors.Is(err, store.ErrNotSettleable) {
			return s.lostSettleRace(ctx, tx.ID)
		}
		if err != nil {
			return store.PaymentTransaction{}, false, "", fmt.Errorf("settle payment: %w", err)
		}
		// No ledger write here: the seller is credited from team-order's OrderPaidEvent
		// (internal/consumer), so a payment that loses to a cancel never credits.
		return updated, true, "Thanh toán giả lập thành công!", nil
	}

	// Simulate failure
	updated, err := s.paymentRepo.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusFailed, outcome.ProviderReference)
	if errors.Is(err, store.ErrNotSettleable) {
		return s.lostSettleRace(ctx, tx.ID)
	}
	if err != nil {
		return store.PaymentTransaction{}, false, "", fmt.Errorf("update status: %w", err)
	}
	return updated, false, "Giao dịch thanh toán bị từ chối.", nil
}

// lostSettleRace answers a mock payment whose compare-and-set found the payment no
// longer PENDING/FAILED: a concurrent call paid it (report it as already paid) or
// it was refunded meanwhile (refuse, never reopen it).
func (s *Service) lostSettleRace(ctx context.Context, txID string) (store.PaymentTransaction, bool, string, error) {
	cur, err := s.paymentRepo.GetTransaction(ctx, txID)
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}
	if cur.Status == store.PaymentStatusPaid {
		return cur, true, "Đơn hàng đã được thanh toán trước đó", nil
	}
	if cur.Status == store.PaymentStatusCancelled {
		return store.PaymentTransaction{}, false, "", ErrPaymentCancelled
	}
	return store.PaymentTransaction{}, false, "", ErrPaymentRefunded
}

// settlePaid drives a payment to PAID. With a transactional outbox writer wired
// (production / AD4), the status write and the PaymentSettled event commit in
// one transaction. Without one, it degrades to a status-only update so the flow
// still completes (event emission then depends on the outbox writer being
// wired). It never calls order.UpdateOrderStatus — order transition is driven by
// the emitted event.
func (s *Service) settlePaid(ctx context.Context, tx store.PaymentTransaction, providerRef string) (store.PaymentTransaction, error) {
	eventID := uuid.NewString()
	occurredAt := time.Now().UTC()
	return s.txWriter.SettleTx(ctx, tx.ID, store.PaymentStatusPaid, providerRef,
		func(settled store.PaymentTransaction) (outbox.Row, error) {
			payload, err := events.BuildPaymentSettledEnvelope(
				eventID,
				settled.ID,
				settled.OrderID,
				settled.BuyerID,
				paymentv1.PaymentStatus(settled.Status),
				occurredAt,
				"",
			)
			if err != nil {
				return outbox.Row{}, err
			}
			return outbox.Row{
				EventID:       eventID,
				AggregateType: "Payment",
				AggregateID:   settled.OrderID, // Kafka key = order_id
				EventType:     events.PaymentSettledEventType,
				Payload:       payload,
			}, nil
		})
}

// ── Refund Payment ───────────────────────────────────────────────────

// FindTransaction resolves a payment reference that is either a transaction id or
// an order id (the form the RMA flow uses).
func (s *Service) FindTransaction(ctx context.Context, paymentID string) (store.PaymentTransaction, error) {
	tx, err := s.paymentRepo.GetTransaction(ctx, paymentID)
	if err != nil {
		tx, err = s.paymentRepo.GetTransactionByOrderID(ctx, paymentID)
		if err != nil {
			return store.PaymentTransaction{}, ErrTransactionNotFound
		}
	}
	return tx, nil
}

// OrderSellerID returns the seller of an order as reported by team-order.
func (s *Service) OrderSellerID(ctx context.Context, orderID string) (string, error) {
	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		// an unreachable team-order is not a missing order: say so (503), never 404
		switch status.Code(err) {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
			return "", fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
		}
		return "", fmt.Errorf("%w: %w", ErrOrderNotFound, err)
	}
	if resp.GetOrder() == nil {
		return "", ErrOrderNotFound
	}
	return resp.GetOrder().GetSellerId(), nil
}

// ValidRefundID reports whether id is a caller-chosen refund id: 1-64 characters of
// [A-Za-z0-9._:-] (payment-refund-model D2).
func ValidRefundID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range []byte(id) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == ':', c == '-':
		default:
			return false
		}
	}
	return true
}

// RefundPayment applies a seller or admin refund of amount in strict mode, keyed
// rpc:<refundID> (design D1/D2). A replay of the same id and amount returns the current
// state; ErrRefundIDConflict for the id on another payment or amount; ErrInvalidRefund
// when the payment is not PAID / PARTIALLY_REFUNDED; ErrExceedsRemainder above the
// remainder; ErrInvalidRefundID / ErrInvalidAmount for bad input. paymentID may be a
// transaction id or an order id.
func (s *Service) RefundPayment(
	ctx context.Context,
	paymentID string,
	refundID string,
	amount int64,
	reason string,
) (store.PaymentTransaction, bool, string, error) {
	if paymentID == "" {
		return store.PaymentTransaction{}, false, "", errors.New("payment id is required")
	}
	if !ValidRefundID(refundID) {
		return store.PaymentTransaction{}, false, "", ErrInvalidRefundID
	}
	if amount <= 0 {
		return store.PaymentTransaction{}, false, "", ErrInvalidAmount
	}

	tx, err := s.FindTransaction(ctx, paymentID)
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}

	updated, err := s.refund(ctx, store.RefundRequest{
		PaymentID: tx.ID, Key: "rpc:" + refundID, Source: store.RefundSourceSellerOrAdmin,
		SourceID: refundID, Requested: amount, Reason: reason, Mode: store.RefundStrict,
	})
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}
	return updated, true, "Hoàn tiền thành công", nil
}

// refund runs one ApplyRefund (design D1), maps its refusals and returns the payment
// with its refunds. Never blocked by the seller's balance or hold.
func (s *Service) refund(ctx context.Context, req store.RefundRequest) (store.PaymentTransaction, error) {
	if s.settle == nil {
		return store.PaymentTransaction{}, ErrSettlementNotConfigured
	}
	res, err := s.settle.ApplyRefund(ctx, req)
	switch {
	case errors.Is(err, store.ErrNotRefundable):
		return store.PaymentTransaction{}, ErrInvalidRefund
	case errors.Is(err, store.ErrExceedsRemainder), errors.Is(err, store.ErrRefundIDConflict),
		errors.Is(err, store.ErrTransactionNotFound), errors.Is(err, store.ErrInvalidAmount):
		return store.PaymentTransaction{}, err
	case err != nil:
		return store.PaymentTransaction{}, fmt.Errorf("refund payment: %w", err)
	}
	s.logger.InfoContext(ctx, "payment refund applied",
		"payment_id", req.PaymentID, "order_id", res.Transaction.OrderID,
		"refund_id", req.Key, "requested", res.Refund.RequestedAmount,
		"applied", res.Refund.Amount, "created", res.Created,
		"seller_deducted", res.Deducted)
	return s.withRefunds(ctx, res.Transaction)
}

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

const maxResolutionReason = 200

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
	if s.walletRepo == nil {
		return store.PayoutRequest{}, errors.New("wallet repository not configured")
	}
	if s.ledgerRepo == nil {
		return store.PayoutRequest{}, ErrLedgerNotConfigured
	}
	return s.walletRepo.RequestPayoutTx(ctx, store.Holdback{Window: s.holdWindow, Now: s.now()}, store.PayoutRequest{
		SellerID:       sellerID,
		Amount:         amount,
		BankCode:       bankCode,
		AccountNumber:  accountNumber,
		AccountName:    accountName,
		IdempotencyKey: idempotencyKey,
	})
}

func (s *Service) ResolvePayout(ctx context.Context, payoutID string, outcome store.PayoutStatus, reason string, resolver string) (store.PayoutRequest, error) {
	if payoutID == "" {
		return store.PayoutRequest{}, ErrPayoutNotFound
	}
	if outcome != store.PayoutStatusCompleted && outcome != store.PayoutStatusRejected {
		return store.PayoutRequest{}, ErrInvalidPayoutOutcome
	}
	if utf8.RuneCountInString(reason) > maxResolutionReason {
		return store.PayoutRequest{}, ErrResolutionReasonTooLong
	}
	if s.walletRepo == nil {
		return store.PayoutRequest{}, errors.New("wallet repository not configured")
	}
	if s.ledgerRepo == nil {
		return store.PayoutRequest{}, ErrLedgerNotConfigured
	}
	return s.walletRepo.ResolvePayoutTx(ctx, payoutID, outcome, reason, resolver)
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
