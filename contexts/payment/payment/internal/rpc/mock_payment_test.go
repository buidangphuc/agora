package rpc_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestAMockPaymentAnswersWithoutASentence(t *testing.T) {
	st := newStores()
	h := newHandler(t, st.service(t, payableOrders()), permissiveAudit)
	paid := st.store(t, store.PaymentTransaction{OrderID: "waiting", BuyerID: "buyer-1", Amount: 1000, Status: store.PaymentStatusPending})
	failed := st.store(t, store.PaymentTransaction{OrderID: "other", BuyerID: "buyer-1", Amount: 1000, Status: store.PaymentStatusPending})
	for _, c := range []struct {
		what, id          string
		simulate, success bool
	}{
		{"succeeds", paid.ID, true, true},
		{"is repeated", paid.ID, true, true},
		{"fails", failed.ID, false, false},
	} {
		res, err := h.ProcessMockPayment(userCtx("buyer-1"), &paymentv1.ProcessMockPaymentRequest{TransactionId: c.id, SimulateSuccess: c.simulate})
		if err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		if res.GetSuccess() != c.success || res.GetTransaction().GetId() != c.id {
			t.Errorf("%s: success %v of %s", c.what, res.GetSuccess(), res.GetTransaction().GetId())
		}
		message := res.ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name("message"))
		if got := res.ProtoReflect().Get(message).String(); got != "" {
			t.Errorf("%s: the response holds the sentence %q", c.what, got)
		}
	}
}
