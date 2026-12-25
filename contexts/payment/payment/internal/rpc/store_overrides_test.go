package rpc_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type storeOverrides struct {
	wallets    store.WalletRepository
	ledger     store.LedgerRepository
	settlement store.SettlementLedger
}

func (s *stores) handlerWith(t *testing.T, o storeOverrides) *rpc.Handler {
	t.Helper()
	if o.wallets == nil {
		o.wallets = s.wallets
	}
	if o.ledger == nil {
		o.ledger = s.ledger
	}
	if o.settlement == nil {
		o.settlement = s.settlement
	}
	svc, err := payment.NewService(s.payRepo, o.wallets, &mockOrderClient{}, discardLogger(), s.writer, s.attempts, o.ledger, o.settlement)
	if err != nil {
		t.Fatal(err)
	}
	return newHandler(t, svc, permissiveAudit)
}

func (s *stores) store(t *testing.T, tx store.PaymentTransaction) store.PaymentTransaction {
	t.Helper()
	got, err := s.payments.CreateTransaction(t.Context(), tx)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
