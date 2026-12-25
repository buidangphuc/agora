package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func (f *reviewFixture) reply(ctx context.Context, id, body string) (*engagementv1.ReplyToReviewResponse, error) {
	return f.h.ReplyToReview(ctx, &engagementv1.ReplyToReviewRequest{ReviewId: id, Body: body})
}

func (f *reviewFixture) listed(t *testing.T, listing string) []*engagementv1.Review {
	t.Helper()
	res, err := f.h.ListReviews(t.Context(), &engagementv1.ListReviewsRequest{ListingId: listing})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetReviews()
}

func TestSellerReplyIsListedWithTheReview(t *testing.T) {
	f := newReviewFixture(t)
	rev := f.seed(t, "L-1", "s-1", 2, true)
	if got := f.listed(t, "L-1")[0].GetReply(); got != nil {
		t.Fatalf("reply before any = %v", got)
	}
	res, err := f.reply(userCtx("s-1"), rev.ID, "  Shop xin lỗi bạn  ")
	if err != nil || res.GetReply().GetBody() != "Shop xin lỗi bạn" || res.GetReply().GetCreatedAt() == nil {
		t.Fatalf("reply = %v, %v", res, err)
	}
	got := f.listed(t, "L-1")[0]
	if got.GetReply().GetBody() != "Shop xin lỗi bạn" || got.GetReply().GetCreatedAt() == nil || strings.Contains(got.String(), "s-1") {
		t.Fatalf("listed review = %v", got)
	}
	if _, err := f.reply(userCtx("s-1"), rev.ID, "Nói thêm"); status.Code(err) != codes.AlreadyExists {
		t.Fatalf("second reply: %v, want AlreadyExists", err)
	}
}

func TestOnlyTheSellerOfTheReviewReplies(t *testing.T) {
	f := newReviewFixture(t)
	rev := f.seed(t, "L-1", "s-1", 2, true)
	legacy := f.seed(t, "L-1", "", 2, false)
	for name, c := range map[string]struct {
		ctx  context.Context
		id   string
		want codes.Code
	}{
		"another seller":  {userCtx("s-2"), rev.ID, codes.PermissionDenied},
		"the buyer":       {userCtx("u-seed"), rev.ID, codes.PermissionDenied},
		"an admin":        {adminCtx(), rev.ID, codes.PermissionDenied},
		"no seller known": {userCtx("s-1"), legacy.ID, codes.PermissionDenied},
		"anonymous":       {anonCtx(), rev.ID, codes.Unauthenticated},
		"unknown review":  {userCtx("s-1"), "nope", codes.NotFound},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.reply(c.ctx, c.id, "Cảm ơn bạn"); status.Code(err) != c.want {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
	for _, r := range f.listed(t, "L-1") {
		if r.GetReply() != nil {
			t.Fatalf("a refused reply is stored: %v", r)
		}
	}
}

func TestReplyBodyLimits(t *testing.T) {
	f := newReviewFixture(t)
	rev := f.seed(t, "L-1", "s-1", 2, true)
	for name, body := range map[string]string{"empty": "", "spaces": " \n ", "501 characters": strings.Repeat("ạ", 501)} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.reply(userCtx("s-1"), rev.ID, body); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("err = %v, want InvalidArgument", err)
			}
		})
	}
	_, err := f.reply(userCtx("s-1"), rev.ID, "Gọi shop 0912345678")
	requireTextRefused(t, err)
	if _, err := f.reply(userCtx("s-1"), "", "Cảm ơn"); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("no review id: %v, want InvalidArgument", err)
	}
	if _, err := f.reply(userCtx("s-1"), rev.ID, " "+strings.Repeat("ạ", 500)+" "); err != nil {
		t.Fatalf("500 characters: %v", err)
	}
}
