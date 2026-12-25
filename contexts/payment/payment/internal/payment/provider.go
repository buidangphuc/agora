package payment

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
)

const providerAdapter = "payment-provider"

var ErrInvalidCallback = errors.New("provider callback is not valid")

var errNoProvider = status.Error(codes.FailedPrecondition, "no payment provider is configured")

type Provider interface {
	Name() string
	Methods() []store.PaymentMethod
	RedirectHosts() []string
	Start(ctx context.Context, a store.Attempt) (ProviderStart, error)
	VerifyCallback(ctx context.Context, cb Callback) (ProviderResult, error)
	Ack(k AckKind) CallbackAnswer
	Query(ctx context.Context, a store.Attempt) ([]ProviderResult, error)
	Refund(ctx context.Context, r RefundOrder) (RefundReport, error)
	QueryRefund(ctx context.Context, r RefundOrder) (RefundReport, error)
}

type RefundOrder struct {
	ID            string
	ProviderTxnID string
	Amount        int64
}

type RefundState int

const (
	RefundUnknown RefundState = iota + 1
	RefundPending
	RefundPaid
	RefundRefused
)

type RefundReport struct {
	State       RefundState
	ProviderRef string
	ErrorCode   string
}

type ProviderStart struct {
	RedirectURL string
	ProviderRef string
}

type Callback struct {
	Method string
	Query  string
	Header http.Header
	Body   []byte
}

type ProviderResult struct {
	AttemptID     string
	ProviderTxnID string
	Amount        int64
	Paid          bool
}

func (r ProviderResult) valid() bool {
	if r.AttemptID == "" || len(r.AttemptID) > 64 {
		return false
	}
	return !r.Paid || (r.Amount > 0 && r.ProviderTxnID != "" && len(r.ProviderTxnID) <= 128)
}

type AckKind int

const (
	AckAccepted AckKind = iota + 1
	AckRejected
	AckRetry
)

type CallbackAnswer struct {
	Status      int
	ContentType string
	Body        []byte
}

type liveProvider struct{}

func (liveProvider) Name() string                   { return "" }
func (liveProvider) Methods() []store.PaymentMethod { return nil }
func (liveProvider) RedirectHosts() []string        { return nil }

func (liveProvider) Start(context.Context, store.Attempt) (ProviderStart, error) {
	return ProviderStart{}, errNoProvider
}

func (liveProvider) VerifyCallback(context.Context, Callback) (ProviderResult, error) {
	return ProviderResult{}, errNoProvider
}

func (liveProvider) Ack(AckKind) CallbackAnswer { return CallbackAnswer{Status: http.StatusNotFound} }

func (liveProvider) Query(context.Context, store.Attempt) ([]ProviderResult, error) {
	return nil, errNoProvider
}

func (liveProvider) Refund(context.Context, RefundOrder) (RefundReport, error) {
	return RefundReport{}, errNoProvider
}

func (liveProvider) QueryRefund(context.Context, RefundOrder) (RefundReport, error) {
	return RefundReport{}, errNoProvider
}

type MockProviderOptions struct {
	Secret string
	Store  store.MockProviderStore
}

func NewProvider(set *mockdata.Set, mock MockProviderOptions) (Provider, error) {
	if !set.Active(providerAdapter) {
		return liveProvider{}, nil
	}
	return newMockProvider(mock)
}

func redirectAllowed(raw string, hosts []string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme == "" && u.Host == "" {
		return len(raw) > 1 && raw[0] == '/' && raw[1] != '/' && raw[1] != '\\'
	}
	if u.Scheme != "https" || u.User != nil {
		return false
	}
	for _, h := range hosts {
		if u.Host == h {
			return true
		}
	}
	return false
}
