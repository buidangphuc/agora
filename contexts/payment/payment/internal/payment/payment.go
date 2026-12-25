package payment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// ── Payment Processing ───────────────────────────────────────────────

func (s *Service) PaymentMethods() []store.PaymentMethod {
	return append([]store.PaymentMethod{store.PaymentMethodCOD}, s.provider.Methods()...)
}

func (s *Service) CreatePayment(
	ctx context.Context,
	orderID string,
	callerID string,
) (store.PaymentTransaction, string, error) {
	if orderID == "" {
		return store.PaymentTransaction{}, "", errors.New("order id is required")
	}

	// 1. Fetch order details from the order service
	orderResp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		switch status.Code(err) {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
			return store.PaymentTransaction{}, "", fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
		}
		return store.PaymentTransaction{}, "", fmt.Errorf("%w: %w", ErrOrderNotFound, err)
	}
	order := orderResp.GetOrder()
	if order == nil {
		return store.PaymentTransaction{}, "", ErrOrderNotFound
	}
	// Only the order's buyer may open a payment for it. The transaction's buyer is
	// the order's buyer as reported by the order service, never the request's claim.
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
	method := store.PaymentMethod(order.GetPaymentMethod())
	if !slices.Contains(s.provider.Methods(), method) {
		return store.PaymentTransaction{}, "", ErrPaymentMethodDisabled
	}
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
		// an unreachable order service settles nothing.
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
		// relayer publishes to "payment.events" and the order service consumes it. The
		// old fire-and-forget order.UpdateOrderStatus call is intentionally gone.
		updated, err := s.settlePaid(ctx, tx, providerRef)
		if errors.Is(err, store.ErrNotSettleable) {
			return s.lostSettleRace(ctx, tx.ID)
		}
		if err != nil {
			return store.PaymentTransaction{}, false, "", fmt.Errorf("settle payment: %w", err)
		}
		// No ledger write here: the seller is credited from the order service's OrderPaidEvent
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

// OrderSellerID returns the seller of an order as reported by the order service.
func (s *Service) OrderSellerID(ctx context.Context, orderID string) (string, error) {
	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		// an unreachable order service is not a missing order: say so (503), never 404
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
