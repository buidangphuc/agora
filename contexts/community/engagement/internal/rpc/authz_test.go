package rpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

var userScopes = []string{"listing.read", "engagement:read", "engagement:write"}

func userCtx(id string) context.Context {
	return principalCtx(id, auth.TypeUser, userScopes...)
}

func adminCtx() context.Context {
	return adminCtxAs("admin-1")
}

func anonCtx() context.Context {
	return principalCtx("anonymous", auth.TypeAnonymous, "listing.read")
}

type fixture struct {
	h        *rpc.Handler
	disputes *countingDisputes
	orders   *orderFake
	holds    *holdFake
}

// countingDisputes records how many disputes the service tried to store.
type countingDisputes struct {
	*storetest.FakeDisputeRepository
	creates int
}

func (c *countingDisputes) CreateDispute(ctx context.Context, d store.Dispute) (store.Dispute, error) {
	c.creates++
	return c.FakeDisputeRepository.CreateDispute(ctx, d)
}

type orderParties struct{ buyer, seller string }

// fakeOrders is a static OrderPartiesReader for tests that do not need call counts.
type fakeOrders map[string]orderParties

func (f fakeOrders) GetOrderParties(_ context.Context, id string) (string, string, error) {
	o, ok := f[id]
	if !ok {
		return "", "", upstream.ErrOrderNotFound
	}
	return o.buyer, o.seller, nil
}

// orderFake is fakeOrders with a forced error.
type orderFake struct {
	orders fakeOrders
	err    error
}

func (f *orderFake) GetOrderParties(ctx context.Context, id string) (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	return f.orders.GetOrderParties(ctx, id)
}

// newFixture builds a handler over in-memory repos and seeds an OPEN dispute
// (buyer-1 vs seller-1) directly in the repo, so the read/resolve guards are
// exercised independently of CreateDispute's order verification.
func newFixture(ctx context.Context, t *testing.T) (*fixture, string) {
	t.Helper()
	disputes := &countingDisputes{FakeDisputeRepository: storetest.NewFakeDisputeRepository()}
	orders := &orderFake{orders: fakeOrders{"order-1": {buyer: "buyer-1", seller: "seller-1"}}}
	holds := holdsOf(orders.orders, "r-1")
	h := newHandler(t, deps{
		disputes: engagement.NewDisputeService(disputes, holds, permissiveGate(), nil),
		orders:   orders,
	})
	d, err := disputes.FakeDisputeRepository.CreateDispute(ctx, store.Dispute{
		OrderID: "order-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "r", Status: store.DisputeStatusOpen,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{h: h, disputes: disputes, orders: orders, holds: holds}, d.ID
}

func createDispute(ctx context.Context, f *fixture, orderID, defendant string) (*engagementv1.CreateDisputeResponse, error) {
	return f.h.CreateDispute(ctx, &engagementv1.CreateDisputeRequest{OrderId: orderID, DefendantId: defendant, Reason: "broken", ReturnId: "r-1"})
}

func TestCreateDisputeVerifiesTheOrder(t *testing.T) {
	cases := []struct {
		name      string
		ctx       context.Context
		orderID   string
		defendant string
		orderErr  error
		want      codes.Code
	}{
		{"buyer disputes own order against its seller", userCtx("buyer-1"), "order-1", "seller-1", nil, codes.OK},
		{"unknown order", userCtx("buyer-1"), "order-404", "seller-1", nil, codes.NotFound},
		{"someone else's order", userCtx("buyer-2"), "order-1", "seller-1", nil, codes.NotFound},
		{"seller cannot open against own order", userCtx("seller-1"), "order-1", "buyer-1", nil, codes.NotFound},
		{"another defendant is not read", userCtx("buyer-1"), "order-1", "seller-2", nil, codes.OK},
		{"order service down", userCtx("buyer-1"), "order-1", "seller-1", upstream.ErrHoldUnavailable, codes.Unavailable},
		{"anonymous", anonCtx(), "order-1", "seller-1", nil, codes.Unauthenticated},
		{"no principal", context.Background(), "order-1", "seller-1", nil, codes.Unauthenticated},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, _ := newFixture(t.Context(), t)
			f.holds.err = c.orderErr
			before := f.disputes.creates
			res, err := createDispute(c.ctx, f, c.orderID, c.defendant)
			if got := status.Code(err); got != c.want {
				t.Fatalf("want %v, got %v (%v)", c.want, got, err)
			}
			if c.want == codes.OK {
				if res.GetDispute().GetClaimantId() != "buyer-1" || res.GetDispute().GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN || res.GetDispute().GetDefendantId() != "seller-1" {
					t.Fatalf("unexpected dispute %v", res.GetDispute())
				}
				return
			}
			if res != nil {
				t.Fatalf("nothing may be returned on rejection, got %v", res)
			}
			if f.disputes.creates != before {
				t.Fatal("rejected CreateDispute stored a dispute")
			}
		})
	}
}

func TestGetDisputeOnlyForPartiesAndAdmin(t *testing.T) {
	for _, c := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"claimant", userCtx("buyer-1"), codes.OK},
		{"defendant", userCtx("seller-1"), codes.OK},
		{"admin", adminCtx(), codes.OK},
		{"stranger buyer", userCtx("buyer-2"), codes.NotFound},
		{"stranger seller", userCtx("seller-2"), codes.NotFound},
		{"anonymous", anonCtx(), codes.Unauthenticated},
		{"no principal", context.Background(), codes.Unauthenticated},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, id := newFixture(t.Context(), t)
			res, err := f.h.GetDispute(c.ctx, &engagementv1.GetDisputeRequest{DisputeId: id})
			if got := status.Code(err); got != c.want {
				t.Fatalf("want %v, got %v (%v)", c.want, got, err)
			}
			if c.want == codes.OK && res.GetDispute().GetId() != id {
				t.Fatalf("dispute not returned: %v", res)
			}
			if c.want != codes.OK && res != nil {
				t.Fatalf("no dispute data may be returned on rejection, got %v", res)
			}
		})
	}
}

// A stranger cannot tell a real dispute id from a missing one.
func TestGetDisputeStrangerIndistinguishableFromMissing(t *testing.T) {
	f, id := newFixture(t.Context(), t)
	_, errReal := f.h.GetDispute(userCtx("buyer-2"), &engagementv1.GetDisputeRequest{DisputeId: id})
	_, errMissing := f.h.GetDispute(userCtx("buyer-2"), &engagementv1.GetDisputeRequest{DisputeId: "nope"})
	if status.Code(errReal) != codes.NotFound || errReal.Error() != errMissing.Error() {
		t.Fatalf("real=%v missing=%v", errReal, errMissing)
	}
}

// shopReplyFixture: question on listing-1, owned by seller-1 in the seller_listings projection.
func shopReplyFixture(t *testing.T) (*rpc.Handler, string) {
	t.Helper()
	repo := storetest.NewFakeRepository()
	qaSvc := engagement.NewQAService(storetest.NewFakeQARepository(), nil)
	h := newHandler(t, deps{repo: repo, qa: qaSvc})
	if err := repo.IndexSellerListing(context.Background(), "seller-1", "listing-1"); err != nil {
		t.Fatal(err)
	}
	q, err := qaSvc.AskQuestion(context.Background(), "listing-1", "buyer-1", "ok?")
	if err != nil {
		t.Fatal(err)
	}
	return h, q.ID
}

func TestIsShopReplyDerivedFromListingOwnership(t *testing.T) {
	sellerScopes := append(append([]string{}, userScopes...), "listing.write")
	seller := func(id string) context.Context {
		return principalCtx(id, auth.TypeUser, sellerScopes...)
	}
	for _, c := range []struct {
		name      string
		ctx       context.Context
		requested bool
		want      bool
	}{
		{"owner asks for shop reply", seller("seller-1"), true, true},
		{"owner without flag", seller("seller-1"), false, false},
		{"other seller with listing.write cannot claim it", seller("seller-2"), true, false},
		{"buyer cannot claim it", userCtx("buyer-1"), true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, qid := shopReplyFixture(t)
			res, err := h.AnswerQuestion(c.ctx, &engagementv1.AnswerQuestionRequest{QuestionId: qid, AnswerText: "a", IsShopReply: c.requested})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.GetAnswer().GetIsShopReply(); got != c.want {
				t.Fatalf("is_shop_reply = %v, want %v", got, c.want)
			}
		})
	}
}

// A listing the seller_listings projection does not know has no provable owner,
// so nobody (even a listing.write holder) gets the shop badge.
func TestIsShopReplyFailsClosedForUnknownListing(t *testing.T) {
	h, _ := shopReplyFixture(t)
	// Question on a listing absent from the projection.
	repo := storetest.NewFakeRepository()
	qa := engagement.NewQAService(storetest.NewFakeQARepository(), nil)
	h2 := newHandler(t, deps{repo: repo, qa: qa})
	q, err := qa.AskQuestion(context.Background(), "unindexed-listing", "buyer-1", "ok?")
	if err != nil {
		t.Fatal(err)
	}
	ctx := principalCtx("seller-1", auth.TypeUser, "engagement:write", "listing.write")
	res, err := h2.AnswerQuestion(ctx, &engagementv1.AnswerQuestionRequest{QuestionId: q.ID, AnswerText: "a", IsShopReply: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetAnswer().GetIsShopReply() {
		t.Fatal("unknown listing owner must not yield a shop reply")
	}
	// Unknown question with the flag set is NOT_FOUND, not a leaked internal error.
	_, err = h.AnswerQuestion(ctx, &engagementv1.AnswerQuestionRequest{QuestionId: "nope", AnswerText: "a", IsShopReply: true})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("want NOT_FOUND, got %v", err)
	}
}

func resolve(ctx context.Context, f *fixture, id string) error {
	_, err := f.h.ResolveDispute(ctx, &engagementv1.ResolveDisputeRequest{
		DisputeId: id, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED, Resolution: "refund", Ruling: rulingSeller,
	})
	return err
}

func TestResolveDisputeIsAdminOnly(t *testing.T) {
	for _, c := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"claimant buyer", userCtx("buyer-1"), codes.PermissionDenied},
		{"defendant seller", userCtx("seller-1"), codes.PermissionDenied},
		{"stranger", userCtx("stranger"), codes.PermissionDenied},
		{"anonymous", anonCtx(), codes.Unauthenticated},
		{"no principal", context.Background(), codes.Unauthenticated},
		{"anonymous holding admin scope", principalCtx("anonymous", auth.TypeAnonymous, "admin"), codes.Unauthenticated},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, id := newFixture(t.Context(), t)
			if got := status.Code(resolve(c.ctx, f, id)); got != c.want {
				t.Fatalf("want %v, got %v", c.want, got)
			}
			d, err := f.disputes.GetDispute(context.Background(), id)
			if err != nil || d.Status != store.DisputeStatusOpen {
				t.Fatalf("dispute must stay OPEN: %v %v", d.Status, err)
			}
		})
	}
}

func TestAdminResolvesOnceThenFailedPrecondition(t *testing.T) {
	f, id := newFixture(t.Context(), t)
	if _, err := f.h.ResolveDispute(adminCtx(), &engagementv1.ResolveDisputeRequest{
		DisputeId: id, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING,
	}); err != nil {
		t.Fatalf("admin investigate: %v", err)
	}
	if err := resolve(adminCtx(), f, id); err != nil {
		t.Fatalf("admin resolve: %v", err)
	}
	if got := status.Code(resolve(adminCtx(), f, id)); got != codes.FailedPrecondition {
		t.Fatalf("second resolve: want FAILED_PRECONDITION, got %v", got)
	}
}

// brokenDisputes fails every call with an error carrying storage details.
type brokenDisputes struct {
	*storetest.FakeDisputeRepository
}

var errLeaky = errors.New(`pq: password authentication failed for user "engagement_app" at db.internal:5432`)

func (brokenDisputes) CreateDispute(context.Context, store.Dispute) (store.Dispute, error) {
	return store.Dispute{}, errLeaky
}

func (brokenDisputes) GetDispute(context.Context, string) (store.Dispute, error) {
	return store.Dispute{}, errLeaky
}

type brokenQA struct {
	*storetest.FakeQARepository
}

func (brokenQA) CreateAnswer(context.Context, store.ProductAnswer) (store.ProductAnswer, error) {
	return store.ProductAnswer{}, errLeaky
}

func TestInternalErrorsAreGeneric(t *testing.T) {
	disputes := brokenDisputes{storetest.NewFakeDisputeRepository()}
	qa := brokenQA{storetest.NewFakeQARepository()}
	h := newHandler(t, deps{
		qa:       engagement.NewQAService(qa, nil),
		disputes: engagement.NewDisputeService(disputes, holdsOf(fakeOrders{"order-1": {buyer: "buyer-1", seller: "seller-1"}}, "r-1"), permissiveGate(), nil),
		orders:   fakeOrders{"order-1": {buyer: "buyer-1", seller: "seller-1"}},
	})
	q, err := qa.CreateQuestion(context.Background(), store.ProductQuestion{ListingID: "l", UserID: "buyer-1", QuestionText: "q"})
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]func() error{
		"AnswerQuestion": func() error {
			_, err := h.AnswerQuestion(userCtx("buyer-1"), &engagementv1.AnswerQuestionRequest{QuestionId: q.ID, AnswerText: "a"})
			return err
		},
		"CreateDispute": func() error {
			_, err := createDispute(userCtx("buyer-1"), &fixture{h: h}, "order-1", "seller-1")
			return err
		},
		"GetDispute": func() error {
			_, err := h.GetDispute(userCtx("buyer-1"), &engagementv1.GetDisputeRequest{DisputeId: "d"})
			return err
		},
		"ResolveDispute": func() error {
			_, err := h.ResolveDispute(adminCtx(), &engagementv1.ResolveDisputeRequest{
				DisputeId: "d", Status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED,
			})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()
			if status.Code(err) != codes.Internal {
				t.Fatalf("want INTERNAL, got %v", err)
			}
			if status.Convert(err).Message() != "internal error" {
				t.Fatalf("message leaks detail: %q", status.Convert(err).Message())
			}
		})
	}
}

// Scenario: Dispute escalation: Non-admin cannot rule
func TestResolveDisputeWithRulingIsAdminOnly(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"claimant buyer":   userCtx("buyer-1"),
		"defendant seller": userCtx("seller-1"),
		"anonymous":        anonCtx(),
	} {
		t.Run(name, func(t *testing.T) {
			f, id := newFixture(ctx, t)
			_, err := f.h.ResolveDispute(ctx, &engagementv1.ResolveDisputeRequest{
				DisputeId: id, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED,
				Ruling: engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR,
			})
			want := codes.PermissionDenied
			if name == "anonymous" {
				want = codes.Unauthenticated
			}
			if got := status.Code(err); got != want {
				t.Fatalf("want %v, got %v", want, err)
			}
			d, gerr := f.disputes.GetDispute(ctx, id)
			if gerr != nil || d.Status != store.DisputeStatusOpen || d.Ruling != engagementv1.DisputeRuling_DISPUTE_RULING_UNSPECIFIED {
				t.Fatalf("dispute must be unchanged: %+v %v", d, gerr)
			}
		})
	}
}
