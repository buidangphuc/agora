package rpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func seedReview(t *testing.T, pool *pgxpool.Pool, trace, question, answer string, offsetSec int) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
INSERT INTO eval_review_items (trace_id, question, answer, cards, created_at)
VALUES ($1, $2, $3, '[{"title":"Ao","price":150000,"currency":"VND","image_url":"http://img/1"}]'::jsonb, now() + make_interval(secs => $4::int))
RETURNING item_id::text`, trace, question, answer, offsetSec).Scan(&id)
	if err != nil {
		t.Fatalf("seed review item: %v", err)
	}
	return id
}

func listPending(t *testing.T, svc interface {
	ListReviewItems(context.Context, *evalv1.ListReviewItemsRequest) (*evalv1.ListReviewItemsResponse, error)
}, size int32, token string,
) *evalv1.ListReviewItemsResponse {
	t.Helper()
	r, err := svc.ListReviewItems(asAdmin(), &evalv1.ListReviewItemsRequest{PageSize: size, PageToken: token})
	if err != nil {
		t.Fatalf("ListReviewItems: %v", err)
	}
	return r
}

type labelRow struct {
	verdict, critique, source, mode string
}

func reviewLabels(t *testing.T, pool *pgxpool.Pool, trace string) []labelRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT lower(verdict), critique, source, mode FROM eval_labels WHERE trace_id = $1 AND source = 'moderator_review'`, trace)
	if err != nil {
		t.Fatalf("labels: %v", err)
	}
	defer rows.Close()
	var out []labelRow
	for rows.Next() {
		var l labelRow
		if err := rows.Scan(&l.verdict, &l.critique, &l.source, &l.mode); err != nil {
			t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}

func TestResolveApproveAndRejectMapToPassAndFail_ER03(t *testing.T) {
	svc, pool, _ := env(t)
	a := seedReview(t, pool, "tr-a", "qa", "aa", 0)
	b := seedReview(t, pool, "tr-b", "qb", "ab", 1)
	if _, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: a, Verdict: evalv1.Verdict_VERDICT_PASS}); err != nil {
		t.Fatalf("resolve pass: %v", err)
	}
	if _, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: b, Verdict: evalv1.Verdict_VERDICT_FAIL, ReasonCode: evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_WRONG_FACT, Reason: "wrong price"}); err != nil {
		t.Fatalf("resolve fail: %v", err)
	}
	pa := reviewLabels(t, pool, "tr-a")
	pb := reviewLabels(t, pool, "tr-b")
	if len(pa) != 1 || pa[0] != (labelRow{"pass", "", "moderator_review", "covert"}) {
		t.Fatalf("labels for a = %+v", pa)
	}
	if len(pb) != 1 || pb[0] != (labelRow{"fail", "wrong price", "moderator_review", "covert"}) {
		t.Fatalf("labels for b = %+v", pb)
	}
	if got := listPending(t, svc, 100, ""); len(got.Items) != 0 {
		t.Fatalf("pending after resolve = %d, want 0", len(got.Items))
	}
}

func TestResolveTwiceIsFailedPrecondition_ER04(t *testing.T) {
	svc, pool, _ := env(t)
	id := seedReview(t, pool, "tr-a", "q", "a", 0)
	if _, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: id, Verdict: evalv1.Verdict_VERDICT_PASS}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: id, Verdict: evalv1.Verdict_VERDICT_FAIL, ReasonCode: evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_WRONG_FACT, Reason: "changed my mind"})
	if code(err) != codes.FailedPrecondition {
		t.Fatalf("second resolve code = %v, want FailedPrecondition", code(err))
	}
	ls := reviewLabels(t, pool, "tr-a")
	if len(ls) != 1 || ls[0].verdict != "pass" {
		t.Fatalf("labels after second resolve = %+v, want single pass", ls)
	}
}

func TestResolveUnknownItemIsNotFound_ER05(t *testing.T) {
	svc, _, _ := env(t)
	_, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: uuid.NewString(), Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", code(err))
	}
}

func TestReviewRPCsNeedAdminScope_ER06(t *testing.T) {
	svc, pool, _ := env(t)
	id := seedReview(t, pool, "tr-a", "q", "a", 0)
	for name, ctx := range map[string]context.Context{"labeler": asLabeler(), "buyer": asBuyer()} {
		if _, err := svc.ListReviewItems(ctx, &evalv1.ListReviewItemsRequest{PageSize: 10}); code(err) != codes.PermissionDenied {
			t.Errorf("%s list code = %v, want PermissionDenied", name, code(err))
		}
		if _, err := svc.ResolveReviewItem(ctx, &evalv1.ResolveReviewItemRequest{ItemId: id, Verdict: evalv1.Verdict_VERDICT_PASS}); code(err) != codes.PermissionDenied {
			t.Errorf("%s resolve code = %v, want PermissionDenied", name, code(err))
		}
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_labels WHERE source = 'moderator_review'"); n != 0 {
		t.Fatalf("labels written by denied calls = %d", n)
	}
}

func TestListReviewItemsExposesNoGuardInformation_ER23(t *testing.T) {
	svc, pool, _ := env(t)
	seedReview(t, pool, "trace-secret-123", "Giá bao nhiêu?", "Khoảng 150k", 0)
	if _, err := pool.Exec(context.Background(), `UPDATE eval_trace_snapshots SET tags = ARRAY['assistant','guard_fail','feature:stock','arm:B']`); err != nil {
		t.Fatal(err)
	}
	r := listPending(t, svc, 100, "")
	if len(r.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(r.Items))
	}
	if n := r.ProtoReflect().Descriptor().Fields().Len(); n != 2 {
		t.Fatalf("response fields = %d, want 2", n)
	}
	it := r.Items[0]
	if n := it.ProtoReflect().Descriptor().Fields().Len(); n != 5 {
		t.Fatalf("ReviewItem fields = %d, want 5", n)
	}
	if it.ItemId == "" || it.Question != "Giá bao nhiêu?" || it.Answer != "Khoảng 150k" || it.CreatedAt == nil {
		t.Fatalf("item = %+v", it)
	}
	if len(it.Cards) != 1 {
		t.Fatalf("cards = %d, want 1", len(it.Cards))
	}
	c := it.Cards[0]
	if n := c.ProtoReflect().Descriptor().Fields().Len(); n != 4 {
		t.Fatalf("Card fields = %d, want 4", n)
	}
	if c.Title != "Ao" || c.Price != 150000 || c.Currency != "VND" || c.ImageUrl != "http://img/1" {
		t.Fatalf("card = %+v", c)
	}
	raw, err := proto.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"guard_fail", "feature:stock", "arm:B", "trace-secret-123"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("serialized response contains %q", bad)
		}
	}
}

func TestResolveFailNeedsBoundedReason_ER24(t *testing.T) {
	svc, pool, _ := env(t)
	id := seedReview(t, pool, "tr-a", "q", "a", 0)
	long := strings.Repeat("đ", 501)
	cases := map[string]*evalv1.ResolveReviewItemRequest{
		"empty reason":       {ItemId: id, Verdict: evalv1.Verdict_VERDICT_FAIL, Reason: ""},
		"501 code points":    {ItemId: id, Verdict: evalv1.Verdict_VERDICT_FAIL, ReasonCode: evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_WRONG_FACT, Reason: long},
		"unspecified":        {ItemId: id, Verdict: evalv1.Verdict_VERDICT_UNSPECIFIED, Reason: "x"},
		"unspecified, empty": {ItemId: id, Verdict: evalv1.Verdict_VERDICT_UNSPECIFIED},
	}
	for name, req := range cases {
		_, err := svc.ResolveReviewItem(asAdmin(), req)
		if code(err) != codes.InvalidArgument {
			t.Errorf("%s: code = %v, want InvalidArgument", name, code(err))
		}
	}
	if got := listPending(t, svc, 100, ""); len(got.Items) != 1 {
		t.Fatalf("pending after rejected calls = %d, want 1", len(got.Items))
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_labels WHERE source = 'moderator_review'"); n != 0 {
		t.Fatalf("labels after rejected calls = %d", n)
	}
	exact := strings.Repeat("đ", 500)
	if _, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: id, Verdict: evalv1.Verdict_VERDICT_FAIL, ReasonCode: evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_WRONG_FACT, Reason: exact}); err != nil {
		t.Fatalf("500 code points: %v", err)
	}
	ls := reviewLabels(t, pool, "tr-a")
	if len(ls) != 1 || ls[0].critique != exact {
		t.Fatalf("stored critique mismatch: %d labels", len(ls))
	}
}

func TestListReviewItemsPages_ER25(t *testing.T) {
	svc, pool, _ := env(t)
	want := map[string]bool{}
	for i := 0; i < 150; i++ {
		want[seedReview(t, pool, fmt.Sprintf("tr-%03d", i), "q", "a", i)] = true
	}
	p1 := listPending(t, svc, 100, "")
	if len(p1.Items) != 100 || p1.NextPageToken == "" {
		t.Fatalf("page 1 = %d items, token %q", len(p1.Items), p1.NextPageToken)
	}
	p2 := listPending(t, svc, 100, p1.NextPageToken)
	if len(p2.Items) != 50 || p2.NextPageToken != "" {
		t.Fatalf("page 2 = %d items, token %q", len(p2.Items), p2.NextPageToken)
	}
	seen := map[string]bool{}
	for _, it := range append(p1.Items, p2.Items...) {
		if seen[it.ItemId] {
			t.Fatalf("repeated item %s", it.ItemId)
		}
		seen[it.ItemId] = true
		if !want[it.ItemId] {
			t.Fatalf("unknown item %s", it.ItemId)
		}
	}
	if len(seen) != 150 {
		t.Fatalf("distinct items = %d, want 150", len(seen))
	}
	_, err := svc.ListReviewItems(asAdmin(), &evalv1.ListReviewItemsRequest{PageSize: 101})
	if code(err) != codes.InvalidArgument {
		t.Fatalf("page_size 101 code = %v, want InvalidArgument", code(err))
	}
}
