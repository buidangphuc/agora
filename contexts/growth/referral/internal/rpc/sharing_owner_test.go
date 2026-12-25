package rpc_test

import (
	"context"
	"slices"
	"sort"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

type ownedLinks struct{ *fakeShareLinks }

func (r ownedLinks) ListByCreator(_ context.Context, creator string, limit, offset int) ([]*sharelink.ShareLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var mine []*sharelink.ShareLink
	for _, l := range r.links {
		if l.CreatedBy == creator {
			mine = append(mine, l)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].CreatedAt.After(mine[j].CreatedAt) })
	start := min(offset, len(mine))
	return mine[start:min(start+limit, len(mine))], nil
}

func (r ownedLinks) Delete(_ context.Context, creator, code string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.links[code]
	switch {
	case !ok || l.CreatedBy != creator:
		return sharelink.ErrShareLinkNotFound
	case l.TargetType == "referral":
		return sharelink.ErrInviteLink
	}
	delete(r.links, code)
	return nil
}

func ownerHandler(t *testing.T) *rpc.SharingHandler {
	t.Helper()
	repo := newFakeShareLinks()
	for i, l := range []sharelink.ShareLink{
		{ShortCode: "first", TargetType: "listing", TargetID: "l1", CreatedBy: "alice", ClickCount: 4},
		{ShortCode: "invite", TargetType: "referral", TargetID: "REFA", CreatedBy: "alice"},
		{ShortCode: "third", TargetType: "shop", TargetID: "s1", CreatedBy: "alice"},
		{ShortCode: "visitor", TargetType: "listing", TargetID: "l1"},
	} {
		l.CreatedAt = t0.Add(time.Duration(i) * time.Hour)
		repo.links[l.ShortCode] = &l
	}
	return newSharingHandler(t, ownedLinks{repo})
}

func TestAUserSeesOnlyTheOwnLinks(t *testing.T) {
	h := ownerHandler(t)
	page := func(cursor string) *sharingv1.ListMyShareLinksResponse {
		t.Helper()
		res, err := h.ListMyShareLinks(userCtx("alice"), &sharingv1.ListMyShareLinksRequest{Page: &commonv1.PageRequest{PageSize: 2, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	one := page("")
	two := page(one.GetPage().GetNextCursor())
	var codesSeen []string
	for _, l := range append(one.GetLinks(), two.GetLinks()...) {
		codesSeen = append(codesSeen, l.GetShortCode())
	}
	if !slices.Equal(codesSeen, []string{"third", "invite", "first"}) || two.GetPage().GetNextCursor() != "" {
		t.Fatalf("links = %v with next %q, want the three own links, newest first", codesSeen, two.GetPage().GetNextCursor())
	}
	if l := two.GetLinks()[0]; l.GetTargetKind() != sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING || l.GetTargetId() != "l1" || l.GetClickCount() != 4 || !l.GetCreatedAt().AsTime().Equal(t0) {
		t.Errorf("link = %v", l)
	}
	if res, err := h.ListMyShareLinks(userCtx("bob"), &sharingv1.ListMyShareLinksRequest{}); err != nil || len(res.GetLinks()) != 0 {
		t.Errorf("links of bob = %v, %v; want none", res, err)
	}
	for _, id := range []string{"", "anonymous"} {
		if _, err := h.ListMyShareLinks(userCtx(id), &sharingv1.ListMyShareLinksRequest{}); status.Code(err) != codes.Unauthenticated {
			t.Errorf("caller %q = %v, want Unauthenticated", id, err)
		}
	}
}

func resolves(t *testing.T, h *rpc.SharingHandler, code string) bool {
	t.Helper()
	_, err := h.ResolveShareLink(context.Background(), &sharingv1.ResolveShareLinkRequest{ShortCode: code})
	return err == nil
}

func TestOnlyTheOwnerDeletesALink(t *testing.T) {
	h := ownerHandler(t)
	remove := func(user, code string) codes.Code {
		_, err := h.DeleteShareLink(userCtx(user), &sharingv1.DeleteShareLinkRequest{ShortCode: code})
		return status.Code(err)
	}
	for _, tc := range []struct {
		user, code string
		want       codes.Code
	}{
		{"bob", "first", codes.NotFound},
		{"bob", "unknown", codes.NotFound},
		{"alice", "visitor", codes.NotFound},
		{"", "first", codes.Unauthenticated},
		{"anonymous", "visitor", codes.Unauthenticated},
		{"alice", "", codes.InvalidArgument},
	} {
		if got := remove(tc.user, tc.code); got != tc.want {
			t.Errorf("%q deletes %q = %v, want %v", tc.user, tc.code, got, tc.want)
		}
	}
	if !resolves(t, h, "first") || !resolves(t, h, "visitor") {
		t.Fatal("a refused delete removed a link")
	}
	if got := remove("alice", "first"); got != codes.OK || resolves(t, h, "first") {
		t.Errorf("the owner deletes = %v, want OK and a code that no longer resolves", got)
	}
	if got := remove("alice", "first"); got != codes.NotFound {
		t.Errorf("a second delete = %v, want NotFound", got)
	}
}

func TestAnInviteLinkIsNotDeleted(t *testing.T) {
	h := ownerHandler(t)
	for user, want := range map[string]codes.Code{"alice": codes.FailedPrecondition, "bob": codes.NotFound} {
		if _, err := h.DeleteShareLink(userCtx(user), &sharingv1.DeleteShareLinkRequest{ShortCode: "invite"}); status.Code(err) != want {
			t.Errorf("%s deletes the invite = %v, want %v", user, err, want)
		}
	}
	if !resolves(t, h, "invite") {
		t.Error("the invite no longer resolves")
	}
}
