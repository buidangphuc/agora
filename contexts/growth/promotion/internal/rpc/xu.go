package rpc

import (
	"context"
	"encoding/base64"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	xuDefaultPage = 20
	xuMaxPage     = 50
)

type XuStore interface {
	CheckIn(ctx context.Context, userID string, amount int64, now time.Time) (store.XuAccount, int64, error)
	Get(ctx context.Context, userID string, now time.Time) (store.XuAccount, error)
	ListEntries(ctx context.Context, userID string, after *store.XuCursor, limit int) ([]store.XuEntry, error)
	Liability(ctx context.Context, now time.Time) (store.XuLiability, error)
	Hold(ctx context.Context, checkoutID, userID string, shares []store.XuShare, now time.Time) (int64, error)
	Bind(ctx context.Context, checkoutID string, now time.Time) error
	Release(ctx context.Context, target store.XuHoldTarget, now time.Time) (int64, error)
	Return(ctx context.Context, orderID, key string, amount int64, now time.Time) (int64, error)
}

type XuHandler struct {
	promotionv1.UnimplementedXuServiceServer

	store         XuStore
	checkInAmount int64
	logger        *slog.Logger
	now           func() time.Time
}

func NewXuHandler(s XuStore, checkInAmount int64, logger *slog.Logger) *XuHandler {
	return &XuHandler{store: s, checkInAmount: checkInAmount, logger: orDefault(logger), now: time.Now}
}

func (h *XuHandler) WithClock(now func() time.Time) *XuHandler {
	h.now = now
	return h
}

func requireUser(ctx context.Context) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if p.Type != auth.TypeUser {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "user principal required")
	}
	return p, nil
}

func (h *XuHandler) CheckIn(ctx context.Context, _ *promotionv1.CheckInRequest) (*promotionv1.CheckInResponse, error) {
	p, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	account, earned, err := h.store.CheckIn(ctx, p.ID, h.checkInAmount, h.now())
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.CheckInResponse{Streak: account.Streak, EarnedXu: earned, BalanceXu: account.Balance}, nil
}

func (h *XuHandler) GetMyXu(ctx context.Context, _ *promotionv1.GetMyXuRequest) (*promotionv1.GetMyXuResponse, error) {
	p, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	account, err := h.store.Get(ctx, p.ID, h.now())
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.GetMyXuResponse{
		BalanceXu:    account.Balance,
		Streak:       account.Streak,
		LastCheckin:  protoTime(account.LastCheckIn),
		NextExpiryAt: protoTime(account.NextExpiryAt),
		NextExpiryXu: account.NextExpiryXu,
	}, nil
}

func (h *XuHandler) ListMyXuEntries(ctx context.Context, req *promotionv1.ListMyXuEntriesRequest) (*promotionv1.ListMyXuEntriesResponse, error) {
	p, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	after, ok := decodeXuCursor(req.GetPage().GetCursor())
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "invalid cursor")
	}
	limit := pagination.Clamp(int(req.GetPage().GetPageSize()), xuDefaultPage, xuMaxPage)
	rows, err := h.store.ListEntries(ctx, p.ID, after, limit+1)
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = encodeXuCursor(rows[limit-1])
	}
	out := &promotionv1.ListMyXuEntriesResponse{Page: pageResponse(next)}
	for _, e := range rows {
		out.Entries = append(out.Entries, &promotionv1.XuEntry{Id: e.ID, Kind: xuKindToProto(e.Kind), AmountXu: e.Amount, CreatedAt: protoTime(e.CreatedAt), OrderId: e.OrderID})
	}
	return out, nil
}

func (h *XuHandler) GetXuLiability(ctx context.Context, _ *promotionv1.GetXuLiabilityRequest) (*promotionv1.GetXuLiabilityResponse, error) {
	if _, err := requireStaff(ctx, staffperm.XuView); err != nil {
		return nil, err
	}
	l, err := h.store.Liability(ctx, h.now())
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	out := &promotionv1.GetXuLiabilityResponse{OpenXu: l.Open, ExpiringXu: l.Expiring, HeldXu: l.Held, SpentXu: l.Spent, ReturnedXu: l.Returned, ExpiredXu: l.Expired}
	for _, e := range l.Earned {
		out.Earned = append(out.Earned, &promotionv1.XuEarned{Kind: xuKindToProto(e.Kind), AmountXu: e.Amount})
	}
	return out, nil
}

func xuKindToProto(k store.XuKind) promotionv1.XuEntryKind {
	switch k {
	case store.XuCheckIn:
		return promotionv1.XuEntryKind_XU_ENTRY_KIND_CHECK_IN
	case store.XuReferral:
		return promotionv1.XuEntryKind_XU_ENTRY_KIND_REFERRAL
	case store.XuExpire:
		return promotionv1.XuEntryKind_XU_ENTRY_KIND_EXPIRE
	case store.XuSpend:
		return promotionv1.XuEntryKind_XU_ENTRY_KIND_SPEND
	case store.XuReturn:
		return promotionv1.XuEntryKind_XU_ENTRY_KIND_RETURN
	default:
		return promotionv1.XuEntryKind_XU_ENTRY_KIND_UNSPECIFIED
	}
}

func encodeXuCursor(e store.XuEntry) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(e.CreatedAt.UnixMicro(), 10) + ":" + e.ID))
}

func decodeXuCursor(s string) (*store.XuCursor, bool) {
	if s == "" {
		return nil, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	micros, id, found := strings.Cut(string(raw), ":")
	at, err := strconv.ParseInt(micros, 10, 64)
	if err != nil || !found || id == "" {
		return nil, false
	}
	return &store.XuCursor{CreatedAt: time.UnixMicro(at).UTC(), ID: id}, true
}
