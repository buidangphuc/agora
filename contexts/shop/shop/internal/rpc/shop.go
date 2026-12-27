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
	maxImageBytes   = 10 << 20

	characterNotInRepertoire = "22021"
)

var imageExtensions = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

var errTable = mustErrorTable()

func mustErrorTable() grpcx.ErrorTable {
	t, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: store.ErrNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: store.ErrSlugTaken, Code: codes.AlreadyExists},
		grpcx.Rule{Target: store.ErrVersion, Code: codes.Aborted},
		grpcx.Rule{Target: store.ErrOwnerErased, Code: codes.PermissionDenied},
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
	if errors.Is(err, shop.ErrInvalid) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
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
	if size := req.GetSizeBytes(); !known || size < 1 || size > maxImageBytes {
		return nil, status.Error(codes.InvalidArgument, "a banner is a JPEG, PNG or WebP image of at most 10 MiB")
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

func (h *Handler) SetShopSuspension(ctx context.Context, req *shopv1.SetShopSuspensionRequest) (*shopv1.SetShopSuspensionResponse, error) {
	p, err := requireUser(ctx, staffperm.ShopSuspend)
	if err != nil {
		return nil, err
	}
	reason := ""
	if req.GetSuspended() {
		if reason, err = shop.SuspendReason(req.GetReason()); err != nil {
			return nil, h.fail(ctx, err)
		}
	}
	s, err := h.store.Change(ctx, req.GetShopId(), func(s *shop.Shop) error {
		s.Suspended, s.SuspendReason = req.GetSuspended(), reason
		return h.gate.Do(ctx, auditx.Event{
			ActorID:    p.ID,
			Action:     auditx.ActionShopSetSuspension,
			TargetType: auditx.TargetShop,
			TargetID:   s.ID,
			Metadata: map[string]string{
				"suspended":     strconv.FormatBool(req.GetSuspended()),
				"reason_length": strconv.Itoa(utf8.RuneCountInString(reason)),
			},
		}, func(context.Context) error { return nil })
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.SetShopSuspensionResponse{Shop: h.message(p, s)}, nil
}

func (h *Handler) ImportShop(ctx context.Context, req *shopv1.ImportShopRequest) (*shopv1.ImportShopResponse, error) {
	p, err := auth.RequireService(ctx, scopeImport)
	if err != nil {
		return nil, err
	}
	if p.ID != importer {
		return nil, errNotAllowed
	}
	if req.GetOwnerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "owner_id is required")
	}
	s, err := newShop(req.GetOwnerId(), req.GetName(), req.GetProvince(), req.GetWardCode())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if s.Tagline, err = shop.Tagline(req.GetTagline()); err != nil {
		return nil, h.fail(ctx, err)
	}
	if theme, known := themes[req.GetTheme()]; known {
		s.Theme = theme
	} else if req.GetTheme() != shopv1.ShopTheme_SHOP_THEME_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "unknown theme")
	}
	fallback := s.Slug
	if slug := req.GetSlug(); shop.CheckSlug(slug) == nil {
		s.Slug = slug
	}
	stored, created, err := h.store.Create(ctx, s)
	if errors.Is(err, store.ErrSlugTaken) && s.Slug != fallback {
		s.Slug = fallback
		stored, created, err = h.store.Create(ctx, s)
	}
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &shopv1.ImportShopResponse{Shop: h.message(p, stored), Created: created}, nil
}
