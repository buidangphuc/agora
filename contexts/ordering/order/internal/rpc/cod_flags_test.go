package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	flagOpen      = orderv1.SellerCodFlagStatus_SELLER_COD_FLAG_STATUS_OPEN
	flagResolved  = orderv1.SellerCodFlagStatus_SELLER_COD_FLAG_STATUS_RESOLVED
	flagDismissed = orderv1.SellerCodFlagOutcome_SELLER_COD_FLAG_OUTCOME_DISMISSED
)

type flagEnv struct {
	rmaEnv
	audit *fakeAudit
}

func newFlagEnv(t *testing.T) flagEnv {
	t.Helper()
	w := &fakeAudit{}
	outbox := newPGOutbox(t.Context(), t)
	orders := outbox.orders()
	returns := outbox.returns(store.WithCodFlagRule(store.CodFlagRule{Window: 720 * time.Hour, MinOrders: 1, Percent: 20}))
	svc := newSvc(t, orders, nil, returns, nil, nil, nil, nil, order.WithCodFlags(store.NewPostgresCodFlagRepository(outbox.pool)))
	return flagEnv{rmaEnv: rmaEnv{h: newHandler(t, svc, nil, nil, withAudit(w)), orders: orders, outbox: outbox}, audit: w}
}

func (e flagEnv) list(t *testing.T, st orderv1.SellerCodFlagStatus, cursor string, size int32) *orderv1.ListSellerCodFlagsResponse {
	t.Helper()
	resp, err := e.h.ListSellerCodFlags(adminCtx(), &orderv1.ListSellerCodFlagsRequest{
		Status: st, Page: &commonv1.PageRequest{Cursor: cursor, PageSize: size},
	})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func (e flagEnv) flag(t *testing.T) *orderv1.SellerCodFlag {
	t.Helper()
	id := e.returnIn(t, false, approvedSt, decidedSt)
	if err := e.report(rmaSeller(), id); err != nil {
		t.Fatal(err)
	}
	got := e.list(t, flagOpen, "", 10).GetFlags()
	if len(got) != 1 {
		t.Fatalf("open flags = %v, want one", got)
	}
	return got[0]
}

func (e flagEnv) resolve(ctx context.Context, id, note string, outcome orderv1.SellerCodFlagOutcome) (*orderv1.ResolveSellerCodFlagResponse, error) {
	return e.h.ResolveSellerCodFlag(ctx, &orderv1.ResolveSellerCodFlagRequest{Id: id, Outcome: outcome, Note: note})
}

func adminWithoutOrderScope() context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{Id: "ops", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER, Scopes: []string{"admin"}})
}

func TestSellerFlagsNeedBothAdminScopes(t *testing.T) {
	e := newFlagEnv(t)
	id := e.flag(t).GetId()
	for name, tc := range map[string]struct {
		ctx  context.Context
		code codes.Code
	}{
		"anonymous":                 {context.Background(), codes.Unauthenticated},
		"the seller":                {rmaSeller(), codes.PermissionDenied},
		"an admin of another scope": {adminWithoutOrderScope(), codes.PermissionDenied},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.h.ListSellerCodFlags(tc.ctx, &orderv1.ListSellerCodFlagsRequest{Status: flagOpen})
			wantCode(t, err, tc.code)
			_, err = e.resolve(tc.ctx, id, "x", flagDismissed)
			wantCode(t, err, tc.code)
		})
	}
	if n := e.audit.n(); n != 0 {
		t.Fatalf("audit calls = %d, want 0", n)
	}
}

func TestAdminListsTheFlagsWithTheReturns(t *testing.T) {
	e := newFlagEnv(t)
	first := e.flag(t)
	if first.GetSellerId() != "seller_1" || first.GetSettledCount() != 1 || first.GetDeliveredCount() != 1 ||
		first.GetStatus() != flagOpen || first.GetWindowStart() == nil || first.GetCreatedAt() == nil {
		t.Fatalf("flag = %v", first)
	}
	if rs := first.GetSettledReturns(); len(rs) != 1 || rs[0].GetRefundAmount() != 200000 || rs[0].GetSettledAt() == nil || rs[0].GetOrderId() == "" {
		t.Fatalf("settled returns = %v", rs)
	}
	if _, err := e.outbox.pool.Exec(t.Context(), `INSERT INTO seller_cod_flags (id, seller_id, settled_count, delivered_count, window_start, created_at)
		SELECT 'f-' || n, 'other-' || n, 5, 6, now(), now() + n * interval '1 minute' FROM generate_series(1, 2) n`); err != nil {
		t.Fatal(err)
	}
	var ids []string
	cursor := ""
	for {
		page := e.list(t, flagOpen, cursor, 2)
		if page.GetPage().GetTotal() != 3 {
			t.Fatalf("total = %d, want 3", page.GetPage().GetTotal())
		}
		for _, f := range page.GetFlags() {
			ids = append(ids, f.GetId())
		}
		if cursor = page.GetPage().GetNextCursor(); cursor == "" {
			break
		}
	}
	if got := strings.Join(ids, ","); got != first.GetId()+",f-1,f-2" {
		t.Fatalf("flags = %s, want each once and the oldest first", got)
	}
	for _, bad := range []*orderv1.ListSellerCodFlagsRequest{{}, {Status: 9}, {Status: flagOpen, Page: &commonv1.PageRequest{Cursor: "!!"}}} {
		_, err := e.h.ListSellerCodFlags(adminCtx(), bad)
		wantCode(t, err, codes.InvalidArgument)
	}
}

func TestResolveIsAuditedFirst(t *testing.T) {
	e := newFlagEnv(t)
	id := e.flag(t).GetId()

	e.audit.err = errors.New("audit is down")
	_, err := e.resolve(adminCtx(), id, "x", flagDismissed)
	wantCode(t, err, codes.Unavailable)
	if n := len(e.list(t, flagOpen, "", 10).GetFlags()); n != 1 {
		t.Fatalf("open flags after a failed audit = %d, want 1", n)
	}

	*e.audit = fakeAudit{during: func() {
		if n := len(e.list(t, flagOpen, "", 10).GetFlags()); n != 1 {
			t.Errorf("open flags while the audit runs = %d, want 1", n)
		}
	}}
	resp, err := e.resolve(adminCtx(), id, "  hàng tươi sống ", flagDismissed)
	if err != nil {
		t.Fatal(err)
	}
	if f := resp.GetFlag(); f.GetStatus() != flagResolved || f.GetOutcome() != flagDismissed || f.GetNote() != "hàng tươi sống" || f.GetResolvedAt() == nil {
		t.Fatalf("resolved flag = %v", f)
	}
	wantAudit(t, e.audit, auditCall{
		"ops", "return.cod_flag_resolve", "user", "seller_1",
		map[string]string{"flag_id": id, "outcome": "dismissed"},
	})
	if n := len(e.list(t, flagResolved, "", 10).GetFlags()); n != 1 {
		t.Fatalf("resolved flags = %d, want 1", n)
	}
}

func TestAClosedFlagIsRefused(t *testing.T) {
	e := newFlagEnv(t)
	id := e.flag(t).GetId()
	if _, err := e.resolve(adminCtx(), id, "x", flagDismissed); err != nil {
		t.Fatal(err)
	}
	before := e.audit.n()
	_, err := e.resolve(adminCtx(), id, "x", flagDismissed)
	wantRefusal(t, err, codes.FailedPrecondition, "seller flag is not open", "COD_FLAG_NOT_OPEN")
	_, err = e.resolve(adminCtx(), "none", "x", flagDismissed)
	wantCode(t, err, codes.NotFound)
	if n := e.audit.n(); n != before {
		t.Fatalf("a refused resolve wrote %d audit entries", n-before)
	}
}

func TestAnInvalidResolveIsRefused(t *testing.T) {
	e := newFlagEnv(t)
	id := e.flag(t).GetId()
	for name, req := range map[string]*orderv1.ResolveSellerCodFlagRequest{
		"no id":           {Outcome: flagDismissed, Note: "x"},
		"no outcome":      {Id: id, Note: "x"},
		"unknown outcome": {Id: id, Outcome: 9, Note: "x"},
		"blank note":      {Id: id, Outcome: flagDismissed, Note: "  "},
		"long note":       {Id: id, Outcome: flagDismissed, Note: strings.Repeat("ạ", 501)},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.h.ResolveSellerCodFlag(adminCtx(), req)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
	if e.audit.n() != 0 || len(e.list(t, flagOpen, "", 10).GetFlags()) != 1 {
		t.Fatal("an invalid resolve changed something")
	}
	if _, err := e.resolve(adminCtx(), id, strings.Repeat("ạ", 500), flagDismissed); err != nil {
		t.Fatalf("a note of 500 characters: %v", err)
	}
}
