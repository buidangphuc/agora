package rpc

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/objects"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

const (
	batchLimit      = 100
	defaultPageSize = 20
	maxPageSize     = 100

	characterNotInRepertoire = "22021"
)

const refusalDomain = "shop"

var imageExtensions = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

var errTable = mustErrorTable()

func refusal(target error, code codes.Code, reason string, metadata map[string]string) grpcx.Rule {
	return grpcx.Rule{Target: target, Code: code, Reason: reason, Domain: refusalDomain, Metadata: metadata}
}

func mustErrorTable() grpcx.ErrorTable {
	var (
		name    = map[string]string{"min": "1", "max": strconv.Itoa(shop.MaxName)}
		tagline = map[string]string{"max": strconv.Itoa(shop.MaxTagline)}
		slug    = map[string]string{"min": strconv.Itoa(shop.MinSlug), "max": strconv.Itoa(shop.MaxSlug)}
		note    = map[string]string{"max": strconv.Itoa(shop.MaxSuspendNote)}
		banner  = map[string]string{"max_bytes": strconv.Itoa(shop.MaxBannerBytes)}
	)
	t, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: store.ErrNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: store.ErrOwnerErased, Code: codes.PermissionDenied},
		refusal(store.ErrSlugTaken, codes.AlreadyExists, "SLUG_TAKEN", nil),
		refusal(store.ErrVersion, codes.Aborted, "SHOP_CHANGED", nil),
		refusal(shop.ErrNameLength, codes.InvalidArgument, "SHOP_NAME_LENGTH", name),
		refusal(shop.ErrNameCharacters, codes.InvalidArgument, "SHOP_NAME_CHARACTERS", nil),
		refusal(shop.ErrNameRefused, codes.InvalidArgument, "SHOP_NAME_REFUSED", nil),
		refusal(shop.ErrTaglineLength, codes.InvalidArgument, "SHOP_TAGLINE_LENGTH", tagline),
		refusal(shop.ErrTaglineCharacters, codes.InvalidArgument, "SHOP_TAGLINE_CHARACTERS", nil),
		refusal(shop.ErrTaglineRefused, codes.InvalidArgument, "SHOP_TAGLINE_REFUSED", nil),
		refusal(shop.ErrSlugForm, codes.InvalidArgument, "SLUG_INVALID", slug),
		refusal(shop.ErrSlugLikeID, codes.InvalidArgument, "SLUG_LIKE_ID", nil),
		refusal(shop.ErrSlugReserved, codes.InvalidArgument, "SLUG_RESERVED", nil),
		refusal(shop.ErrProvinceUnknown, codes.InvalidArgument, "PROVINCE_UNKNOWN", nil),
		refusal(shop.ErrWardNotInProvince, codes.InvalidArgument, "WARD_NOT_IN_PROVINCE", nil),
		refusal(shop.ErrBannerNotOfShop, codes.InvalidArgument, "BANNER_NOT_OF_SHOP", nil),
		refusal(shop.ErrBannerType, codes.InvalidArgument, "BANNER_TYPE", nil),
		refusal(shop.ErrBannerSize, codes.InvalidArgument, "BANNER_SIZE", banner),
		refusal(shop.ErrSuspendCodeRequired, codes.InvalidArgument, "SUSPEND_REASON_REQUIRED", nil),
		refusal(shop.ErrSuspendNoteRequired, codes.InvalidArgument, "SUSPEND_NOTE_REQUIRED", nil),
		refusal(shop.ErrSuspendNoteLength, codes.InvalidArgument, "SUSPEND_NOTE_LENGTH", note),
		refusal(shop.ErrSuspendNoteCharacters, codes.InvalidArgument, "SUSPEND_NOTE_CHARACTERS", nil),
	)
	if err != nil {
		panic(err)
	}
	return t
}

type Handler struct {
	shopv1.UnimplementedShopServiceServer
	store   *store.Postgres
	objects objects.Store
	gate    *auditx.Gate
	logger  *slog.Logger
}

func NewHandler(s *store.Postgres, o objects.Store, audit auditx.Writer, logger *slog.Logger) *Handler {
	return &Handler{store: s, objects: o, gate: auditx.NewGate(audit, logger), logger: logger}
}

func (h *Handler) fail(ctx context.Context, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == characterNotInRepertoire {
		return status.Error(codes.InvalidArgument, "a text must not contain the NUL character")
	}
	return grpcx.Status(ctx, h.logger, err, errTable)
}

func newShop(ownerID, name string, province identityv1.Province, ward string) (shop.Shop, error) {
	name, err := shop.Name(name)
	if err != nil {
		return shop.Shop{}, err
	}
	if err := shop.CheckPlace(province, ward); err != nil {
		return shop.Shop{}, err
	}
	id := uuid.NewString()
	return shop.Shop{ID: id, OwnerID: ownerID, Name: name, Slug: shop.DefaultSlug(id),
		Province: province, WardCode: ward, Theme: shop.ThemeDefault}, nil
}

func (h *Handler) CreateShop(ctx context.Context, req *shopv1.CreateShopRequest) (*shopv1.CreateShopResponse, error) {
	p, err := requireUser(ctx, scopeWrite)
	if err != nil {
		return nil, err
	}
	s, err := newShop(p.ID, req.GetName(), req.GetProvince(), req.GetWardCode())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if slug := req.GetSlug(); slug != "" {
		if err := shop.CheckSlug(slug); err != nil {
			return nil, h.fail(ctx, err)
		}
		s.Slug = slug
	}
	stored, created, err := h.store.Create(ctx, s)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.CreateShopResponse{Shop: h.message(p, stored), Created: created}, nil
}

func managed(p auth.Principal, apply func(*shop.Shop) error) func(*shop.Shop) error {
	return func(s *shop.Shop) error {
		if !canManage(p, *s) {
			return errNotAllowed
		}
		return apply(s)
	}
}

func patch(s *shop.Shop, req *shopv1.UpdateShopRequest) (err error) {
	if req.Name != nil {
		if s.Name, err = shop.Name(req.GetName()); err != nil {
			return err
		}
	}
	if req.Slug != nil {
		if err := shop.CheckSlug(req.GetSlug()); err != nil {
			return err
		}
		s.Slug = req.GetSlug()
	}
	if (req.Province == nil) != (req.WardCode == nil) {
		return status.Error(codes.InvalidArgument, "province and ward_code are set together")
	}
	if req.Province != nil {
		if err := shop.CheckPlace(req.GetProvince(), req.GetWardCode()); err != nil {
			return err
		}
		s.Province, s.WardCode = req.GetProvince(), req.GetWardCode()
	}
	if req.Tagline != nil {
		if s.Tagline, err = shop.Tagline(req.GetTagline()); err != nil {
			return err
		}
	}
	if req.BannerKey != nil {
		if err := shop.CheckBannerKey(s.ID, req.GetBannerKey()); err != nil {
			return err
		}
		s.BannerKey = req.GetBannerKey()
	}
	if req.Theme != nil {
		theme, known := themes[req.GetTheme()]
		if !known {
			return status.Error(codes.InvalidArgument, "unknown theme")
		}
		s.Theme = theme
	}
	return nil
}

func (h *Handler) UpdateShop(ctx context.Context, req *shopv1.UpdateShopRequest) (*shopv1.UpdateShopResponse, error) {
	p, err := requireUser(ctx, scopeWrite)
	if err != nil {
		return nil, err
	}
	s, err := h.store.Update(ctx, req.GetShopId(), req.GetExpectedVersion(), managed(p, func(s *shop.Shop) error {
		return patch(s, req)
	}))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.UpdateShopResponse{Shop: h.message(p, s)}, nil
}

func (h *Handler) setClosed(ctx context.Context, shopID string, closed bool) (*shopv1.Shop, error) {
	p, err := requireUser(ctx, scopeWrite)
	if err != nil {
		return nil, err
	}
	s, err := h.store.Change(ctx, shopID, managed(p, func(s *shop.Shop) error {
		s.ClosedByOwner = closed
		return nil
	}))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return h.message(p, s), nil
}

func (h *Handler) CloseShop(ctx context.Context, req *shopv1.CloseShopRequest) (*shopv1.CloseShopResponse, error) {
	s, err := h.setClosed(ctx, req.GetShopId(), true)
	if err != nil {
		return nil, err
	}
	return &shopv1.CloseShopResponse{Shop: s}, nil
}

func (h *Handler) ReopenShop(ctx context.Context, req *shopv1.ReopenShopRequest) (*shopv1.ReopenShopResponse, error) {
	s, err := h.setClosed(ctx, req.GetShopId(), false)
	if err != nil {
		return nil, err
	}
	return &shopv1.ReopenShopResponse{Shop: s}, nil
}

func (h *Handler) GetShopImageUploadUrl(ctx context.Context, req *shopv1.GetShopImageUploadUrlRequest) (*shopv1.GetShopImageUploadUrlResponse, error) {
	p, err := requireUser(ctx, scopeWrite)
	if err != nil {
		return nil, err
	}
	s, err := h.store.GetByID(ctx, req.GetShopId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if !canManage(p, s) {
		return nil, errNotAllowed
	}
	ext, known := imageExtensions[req.GetContentType()]
	if !known {
		return nil, h.fail(ctx, shop.ErrBannerType)
	}
	if size := req.GetSizeBytes(); size < 1 || size > shop.MaxBannerBytes {
		return nil, h.fail(ctx, shop.ErrBannerSize)
	}
	res := &shopv1.GetShopImageUploadUrlResponse{ImageKey: s.ID + "/" + uuid.NewString() + ext}
	err = h.store.WithLiveOwner(ctx, s.OwnerID, func(ctx context.Context) error {
		res.ExpiresAt = timestamppb.New(time.Now().Add(shop.UploadLinkTTL))
		res.UploadUrl, err = h.objects.PresignPut(ctx, res.ImageKey, req.GetContentType(), req.GetSizeBytes(), shop.UploadLinkTTL)
		return err
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return res, nil
}

func (h *Handler) GetShop(ctx context.Context, req *shopv1.GetShopRequest) (*shopv1.GetShopResponse, error) {
	p, err := auth.RequireScopesAllowAnonymous(ctx, scopeRead)
	if err != nil {
		return nil, err
	}
	var s shop.Shop
	switch by := req.GetBy().(type) {
	case *shopv1.GetShopRequest_ShopId:
		s, err = h.store.GetByID(ctx, by.ShopId)
	case *shopv1.GetShopRequest_Slug:
		s, err = h.store.GetBySlug(ctx, by.Slug)
	case *shopv1.GetShopRequest_OwnerId:
		s, err = h.store.GetByOwner(ctx, by.OwnerId)
	default:
		return nil, status.Error(codes.InvalidArgument, "shop_id, slug or owner_id is required")
	}
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.GetShopResponse{Shop: h.message(p, s)}, nil
}

func (h *Handler) ListMyShops(ctx context.Context, _ *shopv1.ListMyShopsRequest) (*shopv1.ListMyShopsResponse, error) {
	p, err := requireUser(ctx, scopeRead)
	if err != nil {
		return nil, err
	}
	s, err := h.store.GetByOwner(ctx, p.ID)
	if errors.Is(err, store.ErrNotFound) {
		return &shopv1.ListMyShopsResponse{}, nil
	}
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.ListMyShopsResponse{Shops: []*shopv1.Shop{h.message(p, s)}}, nil
}

func (h *Handler) BatchGetShops(ctx context.Context, req *shopv1.BatchGetShopsRequest) (*shopv1.BatchGetShopsResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, scopeRead); err != nil {
		return nil, err
	}
	if len(req.GetShopIds())+len(req.GetOwnerIds()) > batchLimit {
		return nil, status.Error(codes.InvalidArgument, "at most 100 ids")
	}
	found, err := h.store.BatchGet(ctx, req.GetShopIds(), req.GetOwnerIds())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	res := &shopv1.BatchGetShopsResponse{}
	for _, s := range found {
		res.Shops = append(res.Shops, &shopv1.ShopSummary{ShopId: s.ID, OwnerId: s.OwnerID, Name: s.Name, Slug: s.Slug})
	}
	return res, nil
}

func encodeCursor(s shop.Shop) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(s.CreatedAt.UnixMicro(), 10) + "|" + s.ID))
}

func decodeCursor(token string) (*store.Cursor, error) {
	if token == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	at, id, found := strings.Cut(string(raw), "|")
	micro, parseErr := strconv.ParseInt(at, 10, 64)
	if err != nil || parseErr != nil || !found || id == "" || !utf8.ValidString(id) {
		return nil, status.Error(codes.InvalidArgument, "invalid cursor")
	}
	return &store.Cursor{CreatedAt: time.UnixMicro(micro).UTC(), ID: id}, nil
}

var statusFilters = map[shopv1.ShopStatus]shop.Status{
	shopv1.ShopStatus_SHOP_STATUS_UNSPECIFIED: 0,
	shopv1.ShopStatus_SHOP_STATUS_ACTIVE:      shop.StatusActive,
	shopv1.ShopStatus_SHOP_STATUS_CLOSED:      shop.StatusClosed,
	shopv1.ShopStatus_SHOP_STATUS_SUSPENDED:   shop.StatusSuspended,
}

func (h *Handler) ListShopsForStaff(ctx context.Context, req *shopv1.ListShopsForStaffRequest) (*shopv1.ListShopsForStaffResponse, error) {
	p, err := requireUser(ctx, staffperm.ShopView)
	if err != nil {
		return nil, err
	}
	after, err := decodeCursor(req.GetPage().GetCursor())
	if err != nil {
		return nil, err
	}
	filter, known := statusFilters[req.GetStatus()]
	if !known {
		return nil, status.Error(codes.InvalidArgument, "unknown status")
	}
	size := pagination.Clamp(int(req.GetPage().GetPageSize()), defaultPageSize, maxPageSize)
	found, err := h.store.ListForStaff(ctx, store.StaffFilter{
		Query: strings.TrimSpace(req.GetQuery()), OwnerID: req.GetOwnerId(), Status: filter, After: after, Limit: size + 1,
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	page := &commonv1.PageResponse{Total: -1}
	if len(found) > size {
		found = found[:size]
		page.NextCursor = encodeCursor(found[size-1])
	}
	res := &shopv1.ListShopsForStaffResponse{Page: page}
	for _, s := range found {
		res.Shops = append(res.Shops, h.message(p, s))
	}
	return res, nil
}

var suspendCodes = map[shopv1.ShopSuspensionReason]shop.SuspendCode{
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_PROHIBITED_GOODS:    shop.SuspendProhibitedGoods,
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_COUNTERFEIT:         shop.SuspendCounterfeit,
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_FRAUD:               shop.SuspendFraud,
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_UNDELIVERED_ORDERS:  shop.SuspendUndeliveredOrders,
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_COMPLAINTS:          shop.SuspendComplaints,
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_IDENTITY_UNVERIFIED: shop.SuspendIdentityUnverified,
	shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_OTHER:               shop.SuspendOther,
}

func suspendCodeMessage(code shop.SuspendCode) shopv1.ShopSuspensionReason {
	for k, v := range suspendCodes {
		if v == code {
			return k
		}
	}
	return shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_UNSPECIFIED
}

func (h *Handler) SetShopSuspension(ctx context.Context, req *shopv1.SetShopSuspensionRequest) (*shopv1.SetShopSuspensionResponse, error) {
	p, err := requireUser(ctx, staffperm.ShopSuspend)
	if err != nil {
		return nil, err
	}
	code, reason := shop.SuspendCode(""), ""
	if req.GetSuspended() {
		code = suspendCodes[req.GetReasonCode()]
		if reason, err = shop.Suspension(code, req.GetReason()); err != nil {
			return nil, h.fail(ctx, err)
		}
	}
	s, err := h.store.Change(ctx, req.GetShopId(), func(s *shop.Shop) error {
		s.Suspended, s.SuspendCode, s.SuspendReason = req.GetSuspended(), code, reason
		return h.gate.Do(ctx, auditx.Event{
			ActorID:    p.ID,
			Action:     auditx.ActionShopSetSuspension,
			TargetType: auditx.TargetShop,
			TargetID:   s.ID,
			Metadata: map[string]string{
				"suspended":     strconv.FormatBool(req.GetSuspended()),
				"reason_code":   string(code),
				"reason_length": strconv.Itoa(utf8.RuneCountInString(reason)),
			},
		}, func(context.Context) error { return nil })
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.SetShopSuspensionResponse{Shop: h.message(p, s)}, nil
}
