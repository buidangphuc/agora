package payment_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type mockOrderClient struct {
	orders      map[string]*orderv1.Order
	err         error
	updateCalls int // counts UpdateOrderStatus calls (must stay 0 after AD4)
}

func (m *mockOrderClient) GetOrder(_ context.Context, req *orderv1.GetOrderRequest, _ ...grpc.CallOption) (*orderv1.GetOrderResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	o, ok := m.orders[req.GetId()]
	if !ok {
		return nil, errors.New("order not found")
	}
	return &orderv1.GetOrderResponse{Order: o}, nil
}

func (m *mockOrderClient) UpdateOrderStatus(_ context.Context, req *orderv1.UpdateOrderStatusRequest, _ ...grpc.CallOption) (*orderv1.UpdateOrderStatusResponse, error) {
	m.updateCalls++
	if m.err != nil {
		return nil, m.err
	}
	o, ok := m.orders[req.GetId()]
	if !ok {
		return nil, errors.New("order not found")
	}
	o.Status = req.GetStatus()
	return &orderv1.UpdateOrderStatusResponse{Order: o}, nil
}

func setupService() (*payment.Service, *fake.InMemoryPaymentRepository, *fake.InMemoryWalletRepository, *mockOrderClient) {
	logger := slog.New(slog.DiscardHandler)
	paymentRepo := fake.NewInMemoryPaymentRepository()
	walletRepo := fake.NewInMemoryWalletRepository(fake.NewInMemoryLedgerRepository())
	orderClient := &mockOrderClient{
		orders: make(map[string]*orderv1.Order),
	}
	svc := newSvc(paymentRepo, walletRepo, orderClient, logger,
		withSettlement(fake.NewInMemorySettlementLedger(paymentRepo, fake.NewInMemoryLedgerRepository())))
	return svc, paymentRepo, walletRepo, orderClient
}

// setupWalletService wires a service with BOTH the payout-request store and the wallet
// ledger (the single source of truth for seller money).
func setupWalletService() (*payment.Service, *fake.InMemoryWalletRepository, *fake.InMemoryLedgerRepository) {
	logger := slog.New(slog.DiscardHandler)
	ledger := fake.NewInMemoryLedgerRepository()
	walletRepo := fake.NewInMemoryWalletRepository(ledger)
	svc := newSvc(fake.NewInMemoryPaymentRepository(), walletRepo, &mockOrderClient{orders: map[string]*orderv1.Order{}}, logger, withLedger(ledger))
	return svc, walletRepo, ledger
}

func credit(ctx context.Context, t *testing.T, ledger *fake.InMemoryLedgerRepository, seller string, amount int64) {
	t.Helper()
	if _, err := ledger.AppendEntry(ctx, store.LedgerEntry{
		SellerID: seller, Type: store.LedgerTypeOrderSettlement, Amount: amount, Status: store.LedgerStatusCompleted,
	}); err != nil {
		t.Fatalf("credit: %v", err)
	}
}

// ── Payment Processing Tests ─────────────────────────────────────────

func TestService_CreatePayment(t *testing.T) {
	ctx := context.Background()

	t.Run("success create new payment", func(t *testing.T) {
		svc, _, _, orderClient := setupService()
		orderClient.orders["order-1"] = &orderv1.Order{
			Id:          "order-1",
			BuyerId:     "buyer-1",
			TotalAmount: 200000,
			Currency:    "VND",
			Status:      orderv1.OrderStatus_ORDER_STATUS_PENDING,
		}

		tx, url, err := svc.CreatePayment(ctx, "order-1", "buyer-1", store.PaymentMethodMockMoMo)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tx.ID == "" {
			t.Fatal("expected generated tx ID")
		}
		if tx.OrderID != "order-1" || tx.Amount != 200000 {
			t.Fatalf("mismatched transaction data: %+v", tx)
		}
		if tx.Status != store.PaymentStatusPending {
			t.Fatalf("expected PENDING status, got %v", tx.Status)
		}
		if url != "/checkout/pay/order-1" {
			t.Fatalf("expected payment URL /checkout/pay/order-1, got %s", url)
		}
	})

	t.Run("caller is not the order's buyer", func(t *testing.T) {
		svc, repo, _, orderClient := setupService()
		orderClient.orders["order-1"] = &orderv1.Order{
			Id:          "order-1",
			BuyerId:     "buyer-1",
			TotalAmount: 200000,
			Currency:    "VND",
			Status:      orderv1.OrderStatus_ORDER_STATUS_PENDING,
		}

		_, _, err := svc.CreatePayment(ctx, "order-1", "intruder", store.PaymentMethodMockMoMo)
		if !errors.Is(err, payment.ErrNotOrderBuyer) {
			t.Fatalf("expected ErrNotOrderBuyer, got %v", err)
		}
		if _, err := repo.GetTransactionByOrderID(ctx, "order-1"); err == nil {
			t.Fatal("a transaction was created for a non-buyer")
		}

		// The real buyer's transaction is recorded against the order's buyer.
		tx, _, err := svc.CreatePayment(ctx, "order-1", "buyer-1", store.PaymentMethodMockMoMo)
		if err != nil {
			t.Fatalf("buyer create: %v", err)
		}
		if tx.BuyerID != "buyer-1" {
			t.Fatalf("tx buyer = %q, want buyer-1", tx.BuyerID)
		}
		// An existing transaction is not handed to someone else either.
		if _, _, err := svc.CreatePayment(ctx, "order-1", "intruder", store.PaymentMethodMockMoMo); !errors.Is(err, payment.ErrNotOrderBuyer) {
			t.Fatalf("existing-tx path: expected ErrNotOrderBuyer, got %v", err)
		}
	})

	t.Run("empty order id", func(t *testing.T) {
		svc, _, _, _ := setupService()
		_, _, err := svc.CreatePayment(ctx, "", "buyer-1", store.PaymentMethodMockMoMo)
		if err == nil {
			t.Fatal("expected error for empty order ID")
		}
	})

	t.Run("order not found", func(t *testing.T) {
		svc, _, _, _ := setupService()
		_, _, err := svc.CreatePayment(ctx, "missing-order", "buyer-1", store.PaymentMethodMockMoMo)
		if !errors.Is(err, payment.ErrOrderNotFound) {
			t.Fatalf("expected ErrOrderNotFound, got %v", err)
		}
	})

	t.Run("order not in pending state", func(t *testing.T) {
		svc, _, _, orderClient := setupService()
		orderClient.orders["order-paid"] = &orderv1.Order{
			Id:      "order-paid",
			BuyerId: "buyer-1",
			Status:  orderv1.OrderStatus_ORDER_STATUS_PAID,
		}

		_, _, err := svc.CreatePayment(ctx, "order-paid", "buyer-1", store.PaymentMethodMockMoMo)
		if !errors.Is(err, payment.ErrInvalidOrderState) {
			t.Fatalf("expected ErrInvalidOrderState, got %v", err)
		}
	})

	t.Run("idempotent return existing transaction", func(t *testing.T) {
		svc, repo, _, orderClient := setupService()
		orderClient.orders["order-1"] = &orderv1.Order{
			Id:          "order-1",
			BuyerId:     "buyer-1",
			TotalAmount: 200000,
			Currency:    "VND",
			Status:      orderv1.OrderStatus_ORDER_STATUS_PENDING,
		}

		tx1, url1, err := svc.CreatePayment(ctx, "order-1", "buyer-1", store.PaymentMethodMockMoMo)
		if err != nil {
			t.Fatalf("first CreatePayment failed: %v", err)
		}

		tx2, url2, err := svc.CreatePayment(ctx, "order-1", "buyer-1", store.PaymentMethodMockMoMo)
		if err != nil {
			t.Fatalf("second CreatePayment failed: %v", err)
		}
		if tx1.ID != tx2.ID {
			t.Fatalf("expected same transaction ID %s, got %s", tx1.ID, tx2.ID)
		}
		if url1 != "/checkout/pay/order-1" || url2 != url1 {
			t.Fatalf("payment URLs %q and %q, want /checkout/pay/order-1 twice", url1, url2)
		}
		if n := len(repo.OrderTransactions("order-1")); n != 1 {
			t.Fatalf("store holds %d transactions for order-1, want 1", n)
		}
	})
}

func TestService_GetPayment(t *testing.T) {
	ctx := context.Background()
	svc, paymentRepo, _, _ := setupService()

	tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
		ID:      "tx-100",
		OrderID: "order-100",
		Amount:  100000,
	})

	t.Run("get by id", func(t *testing.T) {
		res, err := svc.GetPayment(ctx, tx.ID, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.ID != tx.ID {
			t.Fatalf("expected tx ID %s, got %s", tx.ID, res.ID)
		}
	})

	t.Run("get by order id", func(t *testing.T) {
		res, err := svc.GetPayment(ctx, "", tx.OrderID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.ID != tx.ID {
			t.Fatalf("expected tx ID %s, got %s", tx.ID, res.ID)
		}
	})

	t.Run("missing params", func(t *testing.T) {
		_, err := svc.GetPayment(ctx, "", "")
		if err == nil {
			t.Fatal("expected error for empty id and order_id")
		}
	})
}

func TestService_ProcessMockPayment(t *testing.T) {
	ctx := context.Background()

	t.Run("success simulation", func(t *testing.T) {
		svc, paymentRepo, _, orderClient := setupService()
		orderClient.orders["order-1"] = &orderv1.Order{
			Id:     "order-1",
			Status: orderv1.OrderStatus_ORDER_STATUS_PENDING,
		}

		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			OrderID: "order-1",
			Amount:  300000,
			Status:  store.PaymentStatusPending,
		})

		updatedTx, success, _, err := svc.ProcessMockPayment(ctx, tx.ID, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !success {
			t.Fatal("expected success = true")
		}
		if updatedTx.Status != store.PaymentStatusPaid {
			t.Fatalf("expected PAID status, got %v", updatedTx.Status)
		}
		// AD4 (SA-H3): settle no longer calls order.UpdateOrderStatus synchronously.
		// The order transition is driven by the emitted PaymentSettled event
		// (asserted in settle_outbox_test.go), so the order stays PENDING here.
		if orderClient.orders["order-1"].Status != orderv1.OrderStatus_ORDER_STATUS_PENDING {
			t.Fatalf("expected order to remain PENDING (no sync call), got %v", orderClient.orders["order-1"].Status)
		}
	})

	t.Run("failure simulation", func(t *testing.T) {
		svc, paymentRepo, _, orderClient := setupService()
		orderClient.orders["order-2"] = &orderv1.Order{
			Id:     "order-2",
			Status: orderv1.OrderStatus_ORDER_STATUS_PENDING,
		}

		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			OrderID: "order-2",
			Amount:  300000,
			Status:  store.PaymentStatusPending,
		})

		updatedTx, success, _, err := svc.ProcessMockPayment(ctx, tx.ID, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if success {
			t.Fatal("expected success = false")
		}
		if updatedTx.Status != store.PaymentStatusFailed {
			t.Fatalf("expected FAILED status, got %v", updatedTx.Status)
		}
	})

	t.Run("already paid idempotent", func(t *testing.T) {
		svc, paymentRepo, _, _ := setupService()
		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			OrderID: "order-3",
			Amount:  300000,
			Status:  store.PaymentStatusPaid,
		})

		updatedTx, success, _, err := svc.ProcessMockPayment(ctx, tx.ID, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !success {
			t.Fatal("expected success = true")
		}
		if updatedTx.Status != store.PaymentStatusPaid {
			t.Fatalf("expected PAID status, got %v", updatedTx.Status)
		}
	})

	t.Run("transaction not found", func(t *testing.T) {
		svc, _, _, _ := setupService()
		_, _, _, err := svc.ProcessMockPayment(ctx, "non-existent", true)
		if !errors.Is(err, payment.ErrTransactionNotFound) {
			t.Fatalf("expected ErrTransactionNotFound, got %v", err)
		}
	})
}

// ── Refund Tests ─────────────────────────────────────────────────────

func TestService_RefundPayment(t *testing.T) {
	ctx := context.Background()

	t.Run("success refund paid transaction", func(t *testing.T) {
		svc, paymentRepo, _, _ := setupService()
		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			ID:      "tx-refund-1",
			OrderID: "order-10",
			Amount:  500000,
			Status:  store.PaymentStatusPaid,
		})

		updated, ok, msg, err := svc.RefundPayment(ctx, tx.ID, "r1", 500000, "Customer cancellation")
		if err != nil {
			t.Fatalf("RefundPayment failed: %v", err)
		}
		if !ok {
			t.Fatal("expected ok = true")
		}
		if updated.Status != store.PaymentStatusRefunded {
			t.Errorf("want status REFUNDED, got %v", updated.Status)
		}
		if msg == "" {
			t.Error("expected non-empty message")
		}
	})

	t.Run("missing payment id", func(t *testing.T) {
		svc, _, _, _ := setupService()
		_, _, _, err := svc.RefundPayment(ctx, "", "r2", 100000, "reason")
		if err == nil {
			t.Fatal("expected error for empty payment id")
		}
	})

	t.Run("invalid refund amount", func(t *testing.T) {
		svc, paymentRepo, _, _ := setupService()
		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			ID:      "tx-refund-2",
			OrderID: "order-20",
			Amount:  200000,
			Status:  store.PaymentStatusPaid,
		})

		// Amount <= 0
		_, _, _, err := svc.RefundPayment(ctx, tx.ID, "r3", 0, "reason")
		if !errors.Is(err, payment.ErrInvalidAmount) {
			t.Errorf("expected ErrInvalidAmount, got %v", err)
		}

		// Amount > tx.Amount
		_, _, _, err = svc.RefundPayment(ctx, tx.ID, "r4", 300000, "reason")
		if !errors.Is(err, payment.ErrExceedsRemainder) {
			t.Fatalf("expected ErrExceedsRemainder, got %v", err)
		}
	})

	t.Run("refund unpaid transaction error", func(t *testing.T) {
		svc, paymentRepo, _, _ := setupService()
		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			ID:      "tx-refund-3",
			OrderID: "order-30",
			Amount:  200000,
			Status:  store.PaymentStatusPending,
		})

		_, _, _, err := svc.RefundPayment(ctx, tx.ID, "r5", 200000, "reason")
		if !errors.Is(err, payment.ErrInvalidRefund) {
			t.Errorf("expected ErrInvalidRefund for pending tx, got %v", err)
		}
	})

	t.Run("refund already refunded transaction error", func(t *testing.T) {
		svc, paymentRepo, _, _ := setupService()
		tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
			ID:      "tx-refund-4",
			OrderID: "order-40",
			Amount:  200000,
			Status:  store.PaymentStatusRefunded,
		})

		_, _, _, err := svc.RefundPayment(ctx, tx.ID, "r6", 200000, "reason")
		if !errors.Is(err, payment.ErrInvalidRefund) {
			t.Errorf("expected ErrInvalidRefund for refunded tx, got %v", err)
		}
	})

	t.Run("refund transaction not found", func(t *testing.T) {
		svc, _, _, _ := setupService()
		_, _, _, err := svc.RefundPayment(ctx, "non-existent", "r7", 100000, "reason")
		if !errors.Is(err, payment.ErrTransactionNotFound) {
			t.Errorf("expected ErrTransactionNotFound, got %v", err)
		}
	})
}

// ── Seller Wallet & Payout Tests ─────────────────────────────────────

func TestService_GetSellerWallet(t *testing.T) {
	ctx := context.Background()

	t.Run("no ledger entries means zero balance in VND", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		w, err := svc.GetSellerWallet(ctx, "seller-new")
		if err != nil {
			t.Fatalf("GetSellerWallet failed: %v", err)
		}
		if w.SellerID != "seller-new" || w.Balance != 0 || w.Currency != "VND" {
			t.Errorf("unexpected wallet: %+v", w)
		}
	})

	t.Run("balance equals the ledger sum", func(t *testing.T) {
		svc, _, ledger := setupWalletService()
		credit(ctx, t, ledger, "seller-existing", 1500000)
		credit(ctx, t, ledger, "seller-existing", 250000)
		credit(ctx, t, ledger, "other-seller", 999)
		if _, err := svc.RequestWalletPayoutOnce(ctx, "seller-existing", "k-exist", 100000); err != nil {
			t.Fatalf("payout: %v", err)
		}

		w, err := svc.GetSellerWallet(ctx, "seller-existing")
		if err != nil {
			t.Fatalf("GetSellerWallet failed: %v", err)
		}
		sum, _ := ledger.Balance(ctx, "seller-existing")
		if sum != 1650000 || w.Balance != sum {
			t.Errorf("want wallet balance == ledger sum 1650000, got wallet %d ledger %d", w.Balance, sum)
		}
	})

	t.Run("empty seller id error", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		if _, err := svc.GetSellerWallet(ctx, ""); err == nil {
			t.Fatal("expected error for empty seller id")
		}
	})
}

func TestService_RequestPayout(t *testing.T) {
	ctx := context.Background()

	t.Run("payout debits the ledger and links the bank details to the entry", func(t *testing.T) {
		svc, walletRepo, ledger := setupWalletService()
		credit(ctx, t, ledger, "seller-payout-1", 1000000)

		payout, err := svc.RequestPayout(ctx, "seller-payout-1", 400000, "VCB", "1234567890", "NGUYEN VAN A", "k-1")
		if err != nil {
			t.Fatalf("RequestPayout failed: %v", err)
		}
		if payout.ID == "" || payout.Amount != 400000 || payout.Status != store.PayoutStatusPending {
			t.Errorf("unexpected payout: %+v", payout)
		}
		if bal, _ := ledger.Balance(ctx, "seller-payout-1"); bal != 600000 {
			t.Errorf("want ledger balance 600000, got %d", bal)
		}
		entries, _, _ := ledger.ListEntries(ctx, "seller-payout-1", 0, 10)
		var debit *store.LedgerEntry
		for i := range entries {
			if entries[i].Amount == -400000 {
				debit = &entries[i]
			}
		}
		if debit == nil || debit.Type != store.LedgerTypePayout || debit.Status != store.LedgerStatusPending {
			t.Fatalf("missing PENDING payout debit: %+v", entries)
		}
		if payout.LedgerEntryID != debit.ID {
			t.Errorf("payout.LedgerEntryID = %q, want %q", payout.LedgerEntryID, debit.ID)
		}
		stored, err := walletRepo.GetPayoutRequest(ctx, payout.ID)
		if err != nil || stored.LedgerEntryID != debit.ID || stored.BankCode != "VCB" {
			t.Errorf("stored payout not linked: %+v err=%v", stored, err)
		}
	})

	t.Run("payout is limited by the ledger balance", func(t *testing.T) {
		svc, walletRepo, ledger := setupWalletService()
		credit(ctx, t, ledger, "seller-payout-2", 100000)

		_, err := svc.RequestPayout(ctx, "seller-payout-2", 500000, "VCB", "1234567890", "NGUYEN VAN A", "k-2")
		if !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("expected ErrInsufficientBalance, got %v", err)
		}
		if bal, _ := ledger.Balance(ctx, "seller-payout-2"); bal != 100000 {
			t.Errorf("expected ledger balance to remain 100000, got %d", bal)
		}
		if list, _ := walletRepo.ListPayoutRequestsBySellerID(ctx, "seller-payout-2"); len(list) != 0 {
			t.Errorf("no payout request may be recorded, got %d", len(list))
		}
	})

	t.Run("seller who never earned anything cannot pay out", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		_, err := svc.RequestPayout(ctx, "seller-broke", 1, "VCB", "1234567890", "NGUYEN VAN A", "k-3")
		if !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("expected ErrInsufficientBalance, got %v", err)
		}
	})

	t.Run("concurrent RequestPayout and RequestWalletPayout cannot overdraw", func(t *testing.T) {
		svc, _, ledger := setupWalletService()
		credit(ctx, t, ledger, "seller-race", 1000)

		const workers = 40
		var wg sync.WaitGroup
		var ok int32
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				var err error
				if i%2 == 0 {
					_, err = svc.RequestPayout(ctx, "seller-race", 100, "VCB", "123", "ACC", fmt.Sprintf("k-race-%d", i))
				} else {
					_, err = svc.RequestWalletPayoutOnce(ctx, "seller-race", fmt.Sprintf("k-race-w-%d", i), 100)
				}
				if err == nil {
					atomic.AddInt32(&ok, 1)
				} else if !errors.Is(err, store.ErrInsufficientBalance) {
					t.Errorf("unexpected error: %v", err)
				}
			}(i)
		}
		wg.Wait()
		bal, _ := ledger.Balance(ctx, "seller-race")
		if ok != 10 || bal != 0 {
			t.Fatalf("want exactly 10 successful payouts and balance 0, got %d successes, balance %d", ok, bal)
		}
	})

	t.Run("invalid amount error", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		_, err := svc.RequestPayout(ctx, "seller-payout-3", 0, "VCB", "1234567890", "NGUYEN VAN A", "k-5")
		if !errors.Is(err, payment.ErrInvalidAmount) {
			t.Fatalf("expected ErrInvalidAmount for 0 amount, got %v", err)
		}
		_, err = svc.RequestPayout(ctx, "seller-payout-3", -50000, "VCB", "1234567890", "NGUYEN VAN A", "k-6")
		if !errors.Is(err, payment.ErrInvalidAmount) {
			t.Fatalf("expected ErrInvalidAmount for negative amount, got %v", err)
		}
	})

	t.Run("missing bank info error", func(t *testing.T) {
		svc, _, ledger := setupWalletService()
		credit(ctx, t, ledger, "seller-payout-4", 1000000)
		for _, c := range [][3]string{{"", "1", "A"}, {"VCB", "", "A"}, {"VCB", "1", ""}} {
			if _, err := svc.RequestPayout(ctx, "seller-payout-4", 100000, c[0], c[1], c[2], "k-7"); err == nil {
				t.Fatalf("expected error for %v", c)
			}
		}
		if bal, _ := ledger.Balance(ctx, "seller-payout-4"); bal != 1000000 {
			t.Errorf("rejected requests must not debit, balance %d", bal)
		}
	})

	t.Run("missing seller id error", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		if _, err := svc.RequestPayout(ctx, "", 100000, "VCB", "1234567890", "NGUYEN VAN A", "k-8"); err == nil {
			t.Fatal("expected error for empty seller id")
		}
	})
}

func TestService_ListPayoutHistory(t *testing.T) {
	ctx := context.Background()

	t.Run("list multiple payouts", func(t *testing.T) {
		svc, _, ledger := setupWalletService()
		credit(ctx, t, ledger, "seller-hist", 2000000)

		if _, err := svc.RequestPayout(ctx, "seller-hist", 300000, "VCB", "111", "ACC 1", "k-9"); err != nil {
			t.Fatalf("payout 1 failed: %v", err)
		}
		if _, err := svc.RequestPayout(ctx, "seller-hist", 500000, "TCB", "222", "ACC 2", "k-10"); err != nil {
			t.Fatalf("payout 2 failed: %v", err)
		}
		history, err := svc.ListPayoutHistory(ctx, "seller-hist")
		if err != nil || len(history) != 2 {
			t.Fatalf("want 2 payouts, got %d err=%v", len(history), err)
		}
	})

	t.Run("empty history for new seller", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		history, err := svc.ListPayoutHistory(ctx, "seller-no-history")
		if err != nil || len(history) != 0 {
			t.Errorf("want 0 payouts, got %d err=%v", len(history), err)
		}
	})

	t.Run("empty seller id error", func(t *testing.T) {
		svc, _, _ := setupWalletService()
		if _, err := svc.ListPayoutHistory(ctx, ""); err == nil {
			t.Fatal("expected error for empty seller id")
		}
	})
}

// A (partially) refunded payment must never be settled again: that would reopen it
// to further refunds of money already returned.
func TestService_ProcessMockPayment_RefusesRefundedPayments(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		refund int64
	}{{"fully refunded", 500000}, {"partially refunded", 200000}} {
		t.Run(c.name, func(t *testing.T) {
			svc, paymentRepo, _, _ := setupService()
			tx, _ := paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
				ID: "tx-" + c.name, OrderID: "order-" + c.name, Amount: 500000, Status: store.PaymentStatusPaid,
			})
			if _, _, _, err := svc.RefundPayment(ctx, tx.ID, "r1", c.refund, "test"); err != nil {
				t.Fatalf("refund: %v", err)
			}
			for _, success := range []bool{true, false} {
				if _, _, _, err := svc.ProcessMockPayment(ctx, tx.ID, success); !errors.Is(err, payment.ErrPaymentRefunded) {
					t.Fatalf("mock pay (success=%v) of a refunded payment: %v, want ErrPaymentRefunded", success, err)
				}
			}
			got, _ := paymentRepo.GetTransaction(ctx, tx.ID)
			if got.Status == store.PaymentStatusPaid || got.Status == store.PaymentStatusFailed {
				t.Fatalf("status changed to %v", got.Status)
			}
		})
	}
}

// An unreachable order service must not read as a missing order (it would surface as
// 404 to a seller refunding or reading a payment).
func TestService_OrderSellerID_UnreachableOrderServiceIsNotNotFound(t *testing.T) {
	for _, c := range []struct {
		code codes.Code
		want error
	}{
		{codes.Unavailable, payment.ErrOrderServiceUnavailable},
		{codes.DeadlineExceeded, payment.ErrOrderServiceUnavailable},
		{codes.NotFound, payment.ErrOrderNotFound},
	} {
		svc := newSvc(fake.NewInMemoryPaymentRepository(), fake.NewInMemoryWalletRepository(fake.NewInMemoryLedgerRepository()),
			&mockOrderClient{err: status.Error(c.code, "x")}, slog.New(slog.DiscardHandler))
		if _, err := svc.OrderSellerID(context.Background(), "o1"); !errors.Is(err, c.want) {
			t.Fatalf("%v: %v, want %v", c.code, err, c.want)
		}
	}
}

type lookupFailsRepo struct {
	*fake.InMemoryPaymentRepository
	err error
}

func (r lookupFailsRepo) GetTransactionByOrderID(context.Context, string) (store.PaymentTransaction, error) {
	return store.PaymentTransaction{}, r.err
}

func TestCreatePaymentLookupErrorIsReturnedAndInsertsNothing(t *testing.T) {
	ctx := context.Background()
	inner := fake.NewInMemoryPaymentRepository()
	lookupErr := errors.New("connection reset")
	oc := &mockOrderClient{orders: map[string]*orderv1.Order{"o-1": {
		Id: "o-1", BuyerId: "buyer-1", TotalAmount: 1000, Status: orderv1.OrderStatus_ORDER_STATUS_PENDING,
	}}}
	svc := newSvc(lookupFailsRepo{inner, lookupErr}, nil, oc, nil)

	_, _, err := svc.CreatePayment(ctx, "o-1", "buyer-1", store.PaymentMethodMockMoMo)
	if !errors.Is(err, lookupErr) {
		t.Fatalf("got %v, want the lookup error", err)
	}
	if errors.Is(err, payment.ErrInvalidOrderState) {
		t.Fatalf("lookup failure must not read as a precondition failure: %v", err)
	}
	if _, err := inner.GetTransactionByOrderID(ctx, "o-1"); !errors.Is(err, store.ErrTransactionNotFound) {
		t.Fatalf("a transaction was inserted after a lookup failure: %v", err)
	}
}

func TestCreatePaymentNotOrderBuyerDeniedWritesNothing(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, orderClient := setupService()
	orderClient.orders["o-1"] = &orderv1.Order{Id: "o-1", BuyerId: "buyer-1", TotalAmount: 1000, Status: orderv1.OrderStatus_ORDER_STATUS_PENDING}

	if _, _, err := svc.CreatePayment(ctx, "o-1", "intruder", store.PaymentMethodMockMoMo); !errors.Is(err, payment.ErrNotOrderBuyer) {
		t.Fatalf("got %v, want ErrNotOrderBuyer", err)
	}
	if _, err := repo.GetTransactionByOrderID(ctx, "o-1"); !errors.Is(err, store.ErrTransactionNotFound) {
		t.Fatalf("a transaction exists for a non-buyer: %v", err)
	}
}

type lookupBarrierRepo struct {
	store.PaymentRepository
	arrived *sync.WaitGroup
}

func (r lookupBarrierRepo) GetTransactionByOrderID(ctx context.Context, orderID string) (store.PaymentTransaction, error) {
	tx, err := r.PaymentRepository.GetTransactionByOrderID(ctx, orderID)
	r.arrived.Done()
	r.arrived.Wait()
	return tx, err
}

func TestCreatePaymentConcurrentCallsLeaveOneTransaction(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	oc := &mockOrderClient{orders: map[string]*orderv1.Order{"O-10": {
		Id: "O-10", BuyerId: "buyer-1", TotalAmount: 200000, Currency: "VND", Status: orderv1.OrderStatus_ORDER_STATUS_PENDING,
	}}}
	const workers = 8
	var arrived sync.WaitGroup
	arrived.Add(workers)
	svc := newSvc(lookupBarrierRepo{store.NewPostgresPaymentRepository(pool), &arrived}, store.NewPostgresWalletRepository(pool), oc, nil,
		withWriter(store.NewPgTxWriter(pool, outboxStore(t, pool))),
		withLedger(store.NewPostgresLedgerRepository(pool)),
		withSettlement(store.NewPostgresSettlementLedger(pool)))

	ids := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tx, _, err := svc.CreatePayment(ctx, "O-10", "buyer-1", store.PaymentMethodMockMoMo)
			ids[i], errs[i] = tx.ID, err
		}(i)
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil {
			t.Fatalf("call %d: %v", i, errs[i])
		}
		if ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("call %d returned payment %q, want %q", i, ids[i], ids[0])
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM payment_transactions WHERE order_id = 'O-10'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("order O-10 holds %d transactions (err=%v), want 1", n, err)
	}
}

type staleFirstReadRepo struct {
	*fake.InMemoryPaymentRepository
	stale store.PaymentTransaction
	reads int
}

func (r *staleFirstReadRepo) GetTransaction(ctx context.Context, id string) (store.PaymentTransaction, error) {
	r.reads++
	if r.reads == 1 {
		return r.stale, nil
	}
	return r.InMemoryPaymentRepository.GetTransaction(ctx, id)
}

func TestProcessMockPaymentLosingToAConcurrentSettleAnswersSuccess(t *testing.T) {
	ctx := context.Background()
	inner := fake.NewInMemoryPaymentRepository()
	paid, err := inner.CreateTransaction(ctx, store.PaymentTransaction{
		ID: "tx-race", OrderID: "o-race", BuyerID: "b", Amount: 1000, Status: store.PaymentStatusPaid,
	})
	if err != nil {
		t.Fatal(err)
	}
	stale := paid
	stale.Status = store.PaymentStatusPending
	oc := &mockOrderClient{orders: map[string]*orderv1.Order{"o-race": {
		Id: "o-race", BuyerId: "b", TotalAmount: 1000, Status: orderv1.OrderStatus_ORDER_STATUS_PAID,
	}}}
	svc := newSvc(&staleFirstReadRepo{InMemoryPaymentRepository: inner, stale: stale}, nil, oc, nil)

	got, success, _, err := svc.ProcessMockPayment(ctx, "tx-race", true)
	if err != nil || !success || got.Status != store.PaymentStatusPaid {
		t.Fatalf("got status=%v success=%v err=%v, want the settled payment reported as success", got.Status, success, err)
	}
}

func TestProcessMockPaymentOfAPendingPaymentOnANonPendingOrderIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, oc := setupService()
	if _, err := repo.CreateTransaction(ctx, store.PaymentTransaction{ID: "tx-np", OrderID: "o-np", BuyerID: "b", Amount: 1000, Status: store.PaymentStatusPending}); err != nil {
		t.Fatal(err)
	}
	oc.orders["o-np"] = &orderv1.Order{Id: "o-np", BuyerId: "b", TotalAmount: 1000, Status: orderv1.OrderStatus_ORDER_STATUS_SHIPPED}
	if _, _, _, err := svc.ProcessMockPayment(ctx, "tx-np", true); !errors.Is(err, payment.ErrOrderNotAwaitingPayment) {
		t.Fatalf("got %v, want ErrOrderNotAwaitingPayment", err)
	}
}
