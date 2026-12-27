package rpc

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/flashsale"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/listing"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/sponsored"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/voucher"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	scopeAdmin        = "admin"
	scopePromoAdmin   = "promotion.admin"
	scopeListingWrite = "listing.write"
	scopePromoReserve = "promotion.reserve"
)

const errorDomain = "promotion.platform"

var errTable = mustErrorTable()

func mustErrorTable() grpcx.ErrorTable {
	t, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: voucher.ErrInvalidVoucher, Code: codes.InvalidArgument, Message: "invalid voucher"},
		grpcx.Rule{Target: store.ErrUserErased, Code: codes.NotFound, Message: "user not found"},
		grpcx.Rule{Target: voucher.ErrNoReservationID, Code: codes.InvalidArgument},
		grpcx.Rule{Target: store.ErrVoucherNotFound, Code: codes.NotFound, Message: "voucher not found"},
		grpcx.Rule{Target: store.ErrVoucherInactive, Code: codes.FailedPrecondition, Message: "voucher is inactive"},
		grpcx.Rule{Target: voucher.ErrNotSavable, Code: codes.FailedPrecondition, Reason: "VOUCHER_NOT_SAVABLE", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrSaveLimit, Code: codes.FailedPrecondition, Reason: "VOUCHER_SAVE_LIMIT", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrVoucherNotDeletable, Code: codes.FailedPrecondition, Reason: "VOUCHER_NOT_DELETABLE", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrDuplicateCode, Code: codes.AlreadyExists, Message: "voucher code already exists"},
		grpcx.Rule{Target: store.ErrCampaignNotFound, Code: codes.NotFound, Message: "campaign not found"},
		grpcx.Rule{Target: store.ErrCampaignEnded, Code: codes.FailedPrecondition, Message: "campaign has ended"},
		grpcx.Rule{Target: store.ErrCampaignNotScheduled, Code: codes.FailedPrecondition, Message: "campaign is not scheduled"},
		grpcx.Rule{Target: store.ErrCampaignCancelled, Code: codes.FailedPrecondition, Message: "campaign is cancelled"},
		grpcx.Rule{Target: store.ErrFlashBuyerRequired, Code: codes.InvalidArgument, Message: "buyer_id is required for a campaign with a per_buyer_limit"},
		grpcx.Rule{Target: store.ErrIdempotencyMismatch, Code: codes.AlreadyExists, Message: "idempotency_key already used with a different payload"},
		grpcx.Rule{Target: sponsored.ErrInvalidAdCampaign, Code: codes.InvalidArgument, Message: "invalid ad campaign"},
		grpcx.Rule{Target: store.ErrAdCampaignNotFound, Code: codes.NotFound, Message: "ad campaign not found"},
		grpcx.Rule{Target: store.ErrAdCampaignState, Code: codes.FailedPrecondition, Message: "ad campaign state forbids this transition"},
		grpcx.Rule{Target: subscription.ErrInvalidSubscription, Code: codes.InvalidArgument, Message: "invalid subscription"},
		grpcx.Rule{Target: subscription.ErrInsufficientBalance, Code: codes.FailedPrecondition, Message: "insufficient withdrawable balance"},
		grpcx.Rule{Target: subscription.ErrPaymentUnavailable, Code: codes.Unavailable, Message: "payment service unavailable"},
		grpcx.Rule{Target: subscription.ErrNoPaidPlan, Code: codes.FailedPrecondition, Message: "seller has no paid plan"},
		grpcx.Rule{Target: store.ErrPlanNotFound, Code: codes.NotFound, Message: "plan not found"},
		grpcx.Rule{Target: listing.ErrNotFound, Code: codes.InvalidArgument},
		grpcx.Rule{Target: listing.ErrNotOwner, Code: codes.PermissionDenied},
		grpcx.Rule{Target: listing.ErrLookupFailed, Code: codes.Unavailable},
	)
	if err != nil {
		panic(err)
	}
	return t
}

func fail(ctx context.Context, logger *slog.Logger, err error) error {
	if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable && st.Message() == auditx.Message {
		withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: "AUDIT_UNAVAILABLE"})
		if derr == nil {
			return withInfo.Err()
		}
		return st.Err()
	}
	origErr := err
	if errors.Is(err, flashsale.ErrInvalidCampaign) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	err = grpcx.Status(ctx, logger, err, errTable)
	if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable && errors.Is(origErr, listing.ErrLookupFailed) {
		if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: "LISTING_UNAVAILABLE"}); derr == nil {
			return withInfo.Err()
		}
	}
	return err
}

func orDefault(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.Default()
	}
	return logger
}

func requireAdmin(ctx context.Context) (auth.Principal, error) {
	return auth.RequireScopes(ctx, scopeAdmin, scopePromoAdmin)
}

func isStaff(p auth.Principal, permission string) bool {
	return p.Type == auth.TypeUser && p.HasScope(permission)
}

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !isStaff(p, permission) {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "missing staff permission")
	}
	return p, nil
}

func requireCampaignCreator(ctx context.Context) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !isStaff(p, staffperm.CampaignEdit) && !p.HasScope(scopeListingWrite) {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "seller role or campaign permission required")
	}
	return p, nil
}

func isPromotionAdmin(p auth.Principal) bool {
	return p.HasScope(scopePromoAdmin)
}

func requireSeller(ctx context.Context) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !isPromotionAdmin(p) && !p.HasScope(scopeListingWrite) {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "seller or admin role required")
	}
	return p, nil
}

func requireService(ctx context.Context, scope string) (auth.Principal, error) {
	p, err := auth.RequireScopes(ctx, scope)
	if err != nil {
		return auth.Principal{}, err
	}
	if p.Type != auth.TypeService {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "service principal required")
	}
	return p, nil
}

func pageResponse(next string) *commonv1.PageResponse {
	return &commonv1.PageResponse{NextCursor: next}
}

func protoTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func timeFromProto(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}

func voucherToProto(v store.Voucher) *promotionv1.Voucher {
	return &promotionv1.Voucher{
		Id:            v.ID,
		Code:          v.Code,
		Scope:         promotionv1.VoucherScope(v.Scope),
		SellerId:      v.SellerID,
		DiscountType:  promotionv1.DiscountType(v.DiscountType),
		DiscountValue: v.DiscountValue,
		MinSpend:      v.MinSpend,
		MaxDiscount:   v.MaxDiscount,
		Quota:         v.Quota,
		Used:          v.Used,
		StartsAt:      protoTime(v.StartsAt),
		EndsAt:        protoTime(v.EndsAt),
		Active:        v.Active,
		DeactivatedAt: protoTime(v.DeactivatedAt),
		OwnerUserId:   v.OwnerUserID,
		Kind:          promotionv1.VoucherKind(v.Kind),
		PerUserLimit:  v.PerUserLimit,
		NewUserOnly:   v.NewUserOnly,
		Saved:         v.Saved,
	}
}

func campaignToProto(c store.FlashSaleCampaign) *promotionv1.FlashSaleCampaign {
	return &promotionv1.FlashSaleCampaign{
		Id:            c.ID,
		ListingId:     c.ListingID,
		VariantId:     c.VariantID,
		SalePrice:     c.SalePrice,
		StockCap:      c.StockCap,
		StockSold:     c.StockSold,
		PerBuyerLimit: c.PerBuyerLimit,
		StartsAt:      protoTime(c.StartsAt),
		EndsAt:        protoTime(c.EndsAt),
		CancelledAt:   protoTime(c.CancelledAt),
	}
}

func campaignStatusToProto(s string) promotionv1.CampaignStatus {
	switch s {
	case store.CampaignStatusScheduled:
		return promotionv1.CampaignStatus_CAMPAIGN_STATUS_SCHEDULED
	case store.CampaignStatusActive:
		return promotionv1.CampaignStatus_CAMPAIGN_STATUS_ACTIVE
	case store.CampaignStatusEnded:
		return promotionv1.CampaignStatus_CAMPAIGN_STATUS_ENDED
	case store.CampaignStatusCancelled:
		return promotionv1.CampaignStatus_CAMPAIGN_STATUS_CANCELLED
	default:
		return promotionv1.CampaignStatus_CAMPAIGN_STATUS_UNSPECIFIED
	}
}

func campaignStatusFromProto(s promotionv1.CampaignStatus) string {
	switch s {
	case promotionv1.CampaignStatus_CAMPAIGN_STATUS_SCHEDULED:
		return store.CampaignStatusScheduled
	case promotionv1.CampaignStatus_CAMPAIGN_STATUS_ACTIVE:
		return store.CampaignStatusActive
	case promotionv1.CampaignStatus_CAMPAIGN_STATUS_ENDED:
		return store.CampaignStatusEnded
	case promotionv1.CampaignStatus_CAMPAIGN_STATUS_CANCELLED:
		return store.CampaignStatusCancelled
	default:
		return ""
	}
}

func adCampaignToProto(c store.AdCampaign) *promotionv1.AdCampaign {
	return &promotionv1.AdCampaign{
		Id:        c.ID,
		SellerId:  c.SellerID,
		ListingId: c.ListingID,
		Budget:    c.Budget,
		Bid:       c.Bid,
		Status:    promotionv1.AdCampaignStatus(c.Status),
		CreatedAt: protoTime(c.CreatedAt),

		Spent:       c.Spent,
		Impressions: c.Impressions,
		Clicks:      c.Clicks,
		CategoryId:  c.CategoryID,

		UnbilledClicks: c.UnbilledClicks,
	}
}

func planToProto(p store.Plan) *promotionv1.Plan {
	return &promotionv1.Plan{
		Id:       p.ID,
		Name:     promotionv1.PlanTier(p.Tier),
		Price:    p.Price,
		Features: p.Features,
		TermDays: p.TermDays,
	}
}

func subscriptionToProto(s store.SellerSubscription) *promotionv1.SellerSubscription {
	return &promotionv1.SellerSubscription{
		Id:       s.ID,
		SellerId: s.SellerID,
		PlanId:   s.PlanID,
		Tier:     promotionv1.PlanTier(s.Tier),
		Status:   subscriptionStatusToProto(s.Status),
		StartsAt: protoTime(s.CreatedAt),

		CurrentPeriodEnd: protoTime(s.CurrentPeriodEnd),
		AutoRenew:        s.AutoRenew,
	}
}

func subscriptionStatusToProto(s string) promotionv1.SubscriptionStatus {
	switch s {
	case store.SubscriptionStatusActive:
		return promotionv1.SubscriptionStatus_SUBSCRIPTION_STATUS_ACTIVE
	case store.SubscriptionStatusExpired:
		return promotionv1.SubscriptionStatus_SUBSCRIPTION_STATUS_EXPIRED
	case store.SubscriptionStatusCancelled:
		return promotionv1.SubscriptionStatus_SUBSCRIPTION_STATUS_CANCELLED
	default:
		return promotionv1.SubscriptionStatus_SUBSCRIPTION_STATUS_UNSPECIFIED
	}
}

func Register(srv *grpc.Server, v *VoucherHandler, f *FlashSaleHandler, s *SubscriptionHandler, a *SponsoredHandler, x *XuHandler) {
	promotionv1.RegisterVoucherServiceServer(srv, v)
	promotionv1.RegisterFlashSaleServiceServer(srv, f)
	promotionv1.RegisterSubscriptionServiceServer(srv, s)
	promotionv1.RegisterSponsoredServiceServer(srv, a)
	promotionv1.RegisterXuServiceServer(srv, x)
}
