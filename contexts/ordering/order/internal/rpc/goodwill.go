package rpc

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	maxRefundIDBytes     = 64
	maxGoodwillNoteChars = 200
)

func validRefundID(id string) bool {
	if len(id) == 0 || len(id) > maxRefundIDBytes {
		return false
	}
	for _, c := range []byte(id) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == ':', c == '-':
		default:
			return false
		}
	}
	return true
}

func goodwillFromRequest(req *orderv1.CreateGoodwillRefundRequest) (store.Goodwill, error) {
	g := store.Goodwill{
		RefundID: req.GetRefundId(), Goods: req.GetGoodsAmount(), Shipping: req.GetShippingAmount(),
		Note: strings.TrimSpace(req.GetNote()), BorneBy: req.GetBorneBy(),
	}
	_, knownBearer := orderv1.UndoBearer_name[int32(g.BorneBy)]
	var message string
	switch {
	case req.GetOrderId() == "":
		message = "order_id is required"
	case !validRefundID(g.RefundID):
		message = "refund_id is required: 1-64 characters of [A-Za-z0-9._:-]"
	case g.Goods < 0 || g.Shipping < 0 || g.Goods == 0 && g.Shipping == 0:
		message = "the amounts must not be negative and their sum must be above 0"
	case g.Note == "":
		message = "note must have 1 to 200 characters"
	case utf8.RuneCountInString(g.Note) > maxGoodwillNoteChars:
		return store.Goodwill{}, errNoteTooLong
	case !knownBearer:
		message = "unknown borne_by"
	default:
		return g, nil
	}
	return store.Goodwill{}, status.Error(codes.InvalidArgument, message)
}

func (h *OrderHandler) CreateGoodwillRefund(ctx context.Context, req *orderv1.CreateGoodwillRefundRequest) (*orderv1.CreateGoodwillRefundResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	g, err := goodwillFromRequest(req)
	if errors.Is(err, errNoteTooLong) {
		return nil, h.fail(ctx, err, noteTooLongRefusal("note must have 1 to 200 characters", maxGoodwillNoteChars))
	}
	if err != nil {
		return nil, err
	}
	o, err := h.svc.GetOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	a := accessTo(principal, staffperm.PaymentRefund, o.SellerID)
	if a == refused || principal.Type != auth.TypeUser {
		return nil, status.Error(codes.PermissionDenied, "only the order's seller or staff with payment.refund can give money back")
	}
	if g.Bearer() == orderv1.UndoBearer_UNDO_BEARER_AGORA && a != asStaff {
		return nil, status.Error(codes.PermissionDenied, "only staff can choose who bears a refund")
	}
	actor := orderv1.UndoActor_UNDO_ACTOR_SELLER
	if a == asStaff {
		actor = orderv1.UndoActor_UNDO_ACTOR_STAFF
	}
	var u store.Undo
	err = h.audited(ctx, a == asStaff, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionOrderGoodwillRefund, TargetType: auditx.TargetOrder, TargetID: o.ID,
		Metadata: map[string]string{
			"refund_id": g.RefundID, "goods_amount": strconv.FormatInt(g.Goods, 10),
			"shipping_amount": strconv.FormatInt(g.Shipping, 10), "borne_by": g.Bearer().String(),
		},
	}, func(ctx context.Context) error {
		var rerr error
		u, rerr = h.svc.CreateGoodwillRefund(ctx, o.ID, store.By{Role: actor, ID: principal.ID}, g)
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.CreateGoodwillRefundResponse{UndoId: u.ID, Money: u.Money, Xu: u.Xu, Channel: u.Channel, ReturnId: u.ReturnID}, nil
}
