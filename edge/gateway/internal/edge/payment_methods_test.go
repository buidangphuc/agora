package edge_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/grpc"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const listPaymentMethodsPath = "/platform.payment.v1.PaymentService/ListPaymentMethods"

func (p *payoutUpstream) ListPaymentMethods(ctx context.Context, _ *paymentv1.ListPaymentMethodsRequest, _ ...grpc.CallOption) (*paymentv1.ListPaymentMethodsResponse, error) {
	p.lists.Add(1)
	p.note(ctx)
	if p.err != nil {
		return nil, p.err
	}
	return &paymentv1.ListPaymentMethodsResponse{Methods: []paymentv1.PaymentMethod{
		paymentv1.PaymentMethod_PAYMENT_METHOD_COD, paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_CARD,
	}}, nil
}

func TestListPaymentMethodsIsOpenToVisitors(t *testing.T) {
	call, f := payoutEdge(t, &payoutUpstream{}, 0)
	for who, token := range map[string]string{"visitor": "", "buyer": f.token(t, "listing.read")} {
		code, body := call(listPaymentMethodsPath, `{}`, token)
		if code != http.StatusOK || !strings.Contains(strings.ReplaceAll(body, " ", ""), `["PAYMENT_METHOD_COD","PAYMENT_METHOD_MOCK_CARD"]`) {
			t.Errorf("%s = %d %s, want 200 with the methods of payment", who, code, body)
		}
	}
}

func TestListPaymentMethodsIsRetriedAsARead(t *testing.T) {
	up := &payoutUpstream{err: unavailable()}
	call, _ := payoutEdge(t, up, 2)
	if code, body := call(listPaymentMethodsPath, `{}`, ""); code != http.StatusServiceUnavailable {
		t.Fatalf("got %d %s, want 503", code, body)
	}
	if n := up.lists.Load(); n != 3 {
		t.Fatalf("payment received %d calls, want 3", n)
	}
}
