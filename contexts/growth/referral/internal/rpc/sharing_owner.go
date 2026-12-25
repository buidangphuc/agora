package rpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func (h *SharingHandler) ListMyShareLinks(ctx context.Context, req *sharingv1.ListMyShareLinksRequest) (*sharingv1.ListMyShareLinksResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	links, next, err := h.svc.ListMine(ctx, p.ID, int(req.GetPage().GetPageSize()), req.GetPage().GetCursor())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &sharingv1.ListMyShareLinksResponse{Page: &commonv1.PageResponse{NextCursor: next}}
	for _, l := range links {
		kind, _ := enumtext.Parse[sharingv1.ShareTargetType](l.TargetType)
		out.Links = append(out.Links, &sharingv1.MyShareLink{
			ShortCode:  l.ShortCode,
			TargetKind: kind,
			TargetId:   l.TargetID,
			ClickCount: l.ClickCount,
			CreatedAt:  timestamppb.New(l.CreatedAt),
		})
	}
	return out, nil
}

func (h *SharingHandler) DeleteShareLink(ctx context.Context, req *sharingv1.DeleteShareLinkRequest) (*sharingv1.DeleteShareLinkResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteMine(ctx, p.ID, req.GetShortCode()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &sharingv1.DeleteShareLinkResponse{}, nil
}
