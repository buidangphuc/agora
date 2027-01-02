package rpc

import (
	"context"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const maxCodFlagNoteChars = 500

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if accessTo(p, permission) == refused {
		return auth.Principal{}, status.Errorf(codes.PermissionDenied, "staff permission %s required", permission)
	}
	return p, nil
}

func (h *OrderHandler) ListSellerCodFlags(ctx context.Context, req *orderv1.ListSellerCodFlagsRequest) (*orderv1.ListSellerCodFlagsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.CodFlagView); err != nil {
		return nil, err
	}
	wanted := enumtext.Of(req.GetStatus())
	if wanted == "" {
		return nil, status.Error(codes.InvalidArgument, "status is required")
	}
	flags, next, total, err := h.svc.ListCodFlags(ctx, wanted, req.GetPage().GetCursor(),
		pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	wire := make([]*orderv1.SellerCodFlag, 0, len(flags))
	for _, f := range flags {
		wire = append(wire, toWireCodFlag(f))
	}
	return &orderv1.ListSellerCodFlagsResponse{Flags: wire, Page: &commonv1.PageResponse{NextCursor: next, Total: total}}, nil
}

func (h *OrderHandler) ResolveSellerCodFlag(ctx context.Context, req *orderv1.ResolveSellerCodFlagRequest) (*orderv1.ResolveSellerCodFlagResponse, error) {
	principal, err := requireStaff(ctx, staffperm.CodFlagDecide)
	if err != nil {
		return nil, err
	}
	outcome, note := enumtext.Of(req.GetOutcome()), strings.TrimSpace(req.GetNote())
	switch {
	case req.GetId() == "":
		return nil, status.Error(codes.InvalidArgument, "flag id is required")
	case outcome == "":
		return nil, status.Error(codes.InvalidArgument, "outcome must be DISMISSED or ACTIONED")
	case note == "":
		return nil, status.Error(codes.InvalidArgument, "note must have 1 to 500 characters")
	case utf8.RuneCountInString(note) > maxCodFlagNoteChars:
		return nil, h.fail(ctx, errNoteTooLong, noteTooLongRefusal("note must have 1 to 500 characters", maxCodFlagNoteChars))
	}
	flag, err := h.svc.GetCodFlag(ctx, req.GetId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if flag.Status != store.CodFlagOpen {
		return nil, h.fail(ctx, store.ErrCodFlagNotOpen)
	}
	err = h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionReturnCodFlagResolve, TargetType: auditx.TargetUser, TargetID: flag.SellerID,
		Metadata: map[string]string{"flag_id": flag.ID, "outcome": outcome},
	}, func(ctx context.Context) error {
		var rerr error
		flag, rerr = h.svc.ResolveCodFlag(ctx, req.GetId(), outcome, note, principal.ID)
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.ResolveSellerCodFlagResponse{Flag: toWireCodFlag(flag)}, nil
}

func toWireCodFlag(f store.SellerCodFlag) *orderv1.SellerCodFlag {
	st, _ := enumtext.Parse[orderv1.SellerCodFlagStatus](f.Status)
	outcome, _ := enumtext.Parse[orderv1.SellerCodFlagOutcome](f.Outcome)
	w := &orderv1.SellerCodFlag{
		Id:             f.ID,
		SellerId:       f.SellerID,
		SettledCount:   f.SettledCount,
		DeliveredCount: f.DeliveredCount,
		WindowStart:    timestamppb.New(f.WindowStart),
		Status:         st,
		CreatedAt:      timestamppb.New(f.CreatedAt),
		Outcome:        outcome,
		Note:           f.Note,
	}
	if f.ResolvedAt != nil {
		w.ResolvedAt = timestamppb.New(*f.ResolvedAt)
	}
	for _, r := range f.SettledReturns {
		w.SettledReturns = append(w.SettledReturns, &orderv1.SettledReturn{
			ReturnId: r.ReturnID, OrderId: r.OrderID, RefundAmount: r.RefundAmount, SettledAt: timestamppb.New(r.SettledAt),
		})
	}
	return w
}
