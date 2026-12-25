package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

const (
	MockProviderName    = "mock"
	minMockSecretLength = 16

	mockOutcomePaid   = "paid"
	mockOutcomeFailed = "failed"
	mockSignature     = "signature"

	mockRefundEnding   = 1000
	mockRefusedEnding  = 911
	mockTimeoutEnding  = 917
	mockRefundFailures = maxRefundTries
)

type mockProvider struct {
	secret []byte
	store  store.MockProviderStore
}

func newMockProvider(o MockProviderOptions) (*mockProvider, error) {
	if len(o.Secret) < minMockSecretLength {
		return nil, errors.New("MOCK_PROVIDER_SECRET must have at least 16 characters when MOCK_DATA names payment-provider")
	}
	if o.Store == nil {
		return nil, errors.New("mock payment provider: store is required")
	}
	return &mockProvider{secret: []byte(o.Secret), store: o.Store}, nil
}

func (*mockProvider) Name() string { return MockProviderName }

func (*mockProvider) Methods() []store.PaymentMethod {
	return []store.PaymentMethod{store.PaymentMethodMockMoMo, store.PaymentMethodMockBank, store.PaymentMethodMockCard}
}

func (*mockProvider) RedirectHosts() []string { return nil }

func (*mockProvider) Start(_ context.Context, a store.Attempt) (ProviderStart, error) {
	return ProviderStart{RedirectURL: "/checkout/pay/mock/" + url.PathEscape(a.ID), ProviderRef: "mock-" + a.ID}, nil
}

func (p *mockProvider) sign(v url.Values) string {
	unsigned := url.Values{}
	for k, vals := range v {
		if k != mockSignature {
			unsigned[k] = vals
		}
	}
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(unsigned.Encode()))
	return hex.EncodeToString(mac.Sum(nil))
}

func (p *mockProvider) callbackQuery(r ProviderResult) string {
	outcome := mockOutcomeFailed
	if r.Paid {
		outcome = mockOutcomePaid
	}
	v := url.Values{
		"attempt_id": {r.AttemptID},
		"txn_id":     {r.ProviderTxnID},
		"amount":     {strconv.FormatInt(r.Amount, 10)},
		"outcome":    {outcome},
	}
	v.Set(mockSignature, p.sign(v))
	return v.Encode()
}

func (p *mockProvider) VerifyCallback(_ context.Context, cb Callback) (ProviderResult, error) {
	v, err := url.ParseQuery(cb.Query)
	if err != nil {
		return ProviderResult{}, ErrInvalidCallback
	}
	if !hmac.Equal([]byte(p.sign(v)), []byte(v.Get(mockSignature))) {
		return ProviderResult{}, ErrInvalidCallback
	}
	amount, err := strconv.ParseInt(v.Get("amount"), 10, 64)
	if err != nil {
		return ProviderResult{}, ErrInvalidCallback
	}
	r := ProviderResult{AttemptID: v.Get("attempt_id"), ProviderTxnID: v.Get("txn_id"), Amount: amount}
	switch v.Get("outcome") {
	case mockOutcomePaid:
		r.Paid = true
	case mockOutcomeFailed:
	default:
		return ProviderResult{}, ErrInvalidCallback
	}
	return r, nil
}

func (*mockProvider) Ack(k AckKind) CallbackAnswer {
	a := CallbackAnswer{ContentType: "application/json"}
	switch k {
	case AckAccepted:
		a.Status, a.Body = http.StatusOK, []byte(`{"result":"ok"}`)
	case AckRejected:
		a.Status, a.Body = http.StatusBadRequest, []byte(`{"result":"rejected"}`)
	default:
		a.Status, a.Body = http.StatusServiceUnavailable, []byte(`{"result":"retry"}`)
	}
	return a
}

func (p *mockProvider) Query(ctx context.Context, a store.Attempt) ([]ProviderResult, error) {
	payments, err := p.store.MockPayments(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	out := make([]ProviderResult, 0, len(payments))
	for _, pay := range payments {
		out = append(out, ProviderResult{AttemptID: pay.AttemptID, ProviderTxnID: pay.ProviderTxnID, Amount: pay.Amount, Paid: true})
	}
	return out, nil
}

func (p *mockProvider) pay(ctx context.Context, attemptID, txnID string, amount int64) (Callback, error) {
	stored, err := p.store.RecordMockPayment(ctx, store.MockProviderPayment{ProviderTxnID: txnID, AttemptID: attemptID, Amount: amount})
	if err != nil {
		return Callback{}, err
	}
	return p.callback(ProviderResult{AttemptID: stored.AttemptID, ProviderTxnID: stored.ProviderTxnID, Amount: stored.Amount, Paid: true}), nil
}

func (p *mockProvider) callback(r ProviderResult) Callback {
	return Callback{Method: http.MethodGet, Query: p.callbackQuery(r)}
}

var errMockTimeout = errors.New("mock payment provider timed out")

func (p *mockProvider) Refund(ctx context.Context, r RefundOrder) (RefundReport, error) {
	failures := 0
	if r.Amount%mockRefundEnding == mockRefusedEnding {
		failures = mockRefundFailures
	}
	sent, err := p.store.SendMockRefund(ctx, store.MockProviderRefund{ID: r.ID, ProviderTxnID: r.ProviderTxnID, Amount: r.Amount}, failures)
	if err != nil {
		return RefundReport{}, err
	}
	if sent.Sends == 1 && r.Amount%mockRefundEnding == mockTimeoutEnding {
		return RefundReport{}, errMockTimeout
	}
	return mockRefundReport(sent), nil
}

func (p *mockProvider) QueryRefund(ctx context.Context, r RefundOrder) (RefundReport, error) {
	sent, known, err := p.store.MockRefund(ctx, r.ID)
	if err != nil {
		return RefundReport{}, err
	}
	if !known {
		return RefundReport{State: RefundUnknown}, nil
	}
	return mockRefundReport(sent), nil
}

func mockRefundReport(r store.MockProviderRefund) RefundReport {
	if !r.Paid {
		return RefundReport{State: RefundRefused, ErrorCode: "MOCK_REFUSED"}
	}
	sum := sha256.Sum256([]byte(r.ID))
	return RefundReport{State: RefundPaid, ProviderRef: "mock-refund-" + hex.EncodeToString(sum[:8])}
}

var _ Provider = (*mockProvider)(nil)
