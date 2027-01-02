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
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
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
	scopeListingWrite = "listing.write"
	scopePromoReserve = "promotion.reserve"
)

const errorDomain = "promotion.platform"

var errTable = mustErrorTable()

func mustErrorTable() grpcx.ErrorTable {
	t, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: voucher.ErrCodeFormat, Code: codes.InvalidArgument, Reason: "VOUCHER_CODE_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrPerUserLimitRange, Code: codes.InvalidArgument, Reason: "VOUCHER_PER_USER_LIMIT_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrNegativeQuota, Code: codes.InvalidArgument, Reason: "VOUCHER_QUOTA_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrQuotaNotPositive, Code: codes.InvalidArgument, Reason: "VOUCHER_QUOTA_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrQuotaUnlimited, Code: codes.InvalidArgument, Reason: "VOUCHER_QUOTA_UNLIMITED", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrQuotaBelowCurrent, Code: codes.InvalidArgument, Reason: "VOUCHER_QUOTA_BELOW_CURRENT", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrDiscountTypeMissing, Code: codes.InvalidArgument, Reason: "VOUCHER_DISCOUNT_TYPE_REQUIRED", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrDiscountNotPositive, Code: codes.InvalidArgument, Reason: "VOUCHER_DISCOUNT_VALUE_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrPercentAboveMax, Code: codes.InvalidArgument, Reason: "VOUCHER_PERCENT_ABOVE_MAX", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrNegativeMinSpend, Code: codes.InvalidArgument, Reason: "VOUCHER_MIN_SPEND_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrNegativeMaxDiscount, Code: codes.InvalidArgument, Reason: "VOUCHER_MAX_DISCOUNT_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrEndsBeforeStart, Code: codes.InvalidArgument, Reason: "VOUCHER_PERIOD_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrEndsInPast, Code: codes.InvalidArgument, Reason: "VOUCHER_END_IN_PAST", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrNewUserRulesFixed, Code: codes.InvalidArgument, Reason: "VOUCHER_NEW_USER_RULES_FIXED", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrNothingToChange, Code: codes.InvalidArgument, Reason: "VOUCHER_NOTHING_TO_CHANGE", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrInvalidVoucher, Code: codes.InvalidArgument, Message: "invalid voucher"},
		grpcx.Rule{Target: store.ErrUserErased, Code: codes.NotFound, Message: "user not found"},
		grpcx.Rule{Target: voucher.ErrNoReservationID, Code: codes.InvalidArgument},
		grpcx.Rule{Target: store.ErrVoucherNotFound, Code: codes.NotFound, Message: "voucher not found"},
		grpcx.Rule{Target: store.ErrVoucherInactive, Code: codes.FailedPrecondition, Message: "voucher is inactive", Reason: "VOUCHER_INACTIVE", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrBoundToCaller, Code: codes.FailedPrecondition, Reason: "VOUCHER_BOUND_TO_YOU", Domain: errorDomain},
		grpcx.Rule{Target: voucher.ErrEnded, Code: codes.FailedPrecondition, Reason: "VOUCHER_ENDED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrSaveLimit, Code: codes.FailedPrecondition, Reason: "VOUCHER_SAVE_LIMIT", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrVoucherStillRunning, Code: codes.FailedPrecondition, Reason: "VOUCHER_STILL_RUNNING", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrVoucherOfShop, Code: codes.FailedPrecondition, Reason: "VOUCHER_OF_SHOP", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrVoucherBound, Code: codes.FailedPrecondition, Reason: "VOUCHER_BOUND", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrDuplicateCode, Code: codes.AlreadyExists, Message: "voucher code already exists", Reason: "VOUCHER_CODE_TAKEN", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrCampaignNotFound, Code: codes.NotFound, Message: "campaign not found"},
		grpcx.Rule{Target: store.ErrCampaignEnded, Code: codes.FailedPrecondition, Message: "campaign has ended", Reason: "CAMPAIGN_ENDED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrCampaignNotScheduled, Code: codes.FailedPrecondition, Message: "campaign is not scheduled", Reason: "CAMPAIGN_NOT_SCHEDULED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrCampaignCancelled, Code: codes.FailedPrecondition, Message: "campaign is cancelled", Reason: "CAMPAIGN_CANCELLED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrFlashBuyerRequired, Code: codes.InvalidArgument, Message: "buyer_id is required for a campaign with a per_buyer_limit"},
		grpcx.Rule{Target: store.ErrIdempotencyMismatch, Code: codes.AlreadyExists, Message: "idempotency_key already used with a different payload", Reason: "CAMPAIGN_KEY_TAKEN", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrListingRequired, Code: codes.InvalidArgument, Reason: "FLASH_SALE_LISTING_REQUIRED", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrSalePrice, Code: codes.InvalidArgument, Reason: "FLASH_SALE_PRICE_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrStockCap, Code: codes.InvalidArgument, Reason: "FLASH_SALE_STOCK_CAP_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrPerBuyerLimit, Code: codes.InvalidArgument, Reason: "FLASH_SALE_BUYER_LIMIT_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrPeriod, Code: codes.InvalidArgument, Reason: "FLASH_SALE_PERIOD_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrEndsInPast, Code: codes.InvalidArgument, Reason: "FLASH_SALE_END_IN_PAST", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrListingUnknown, Code: codes.InvalidArgument, Reason: "FLASH_SALE_LISTING_NOT_FOUND", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrPriceNotBelow, Code: codes.InvalidArgument, Reason: "FLASH_SALE_PRICE_NOT_BELOW_LISTING", Domain: errorDomain},
		grpcx.Rule{Target: flashsale.ErrVariantNotListing, Code: codes.InvalidArgument, Reason: "FLASH_SALE_VARIANT_UNKNOWN", Domain: errorDomain},
		grpcx.Rule{Target: sponsored.ErrBidTooLow, Code: codes.InvalidArgument, Reason: "AD_BID_TOO_LOW", Domain: errorDomain},
		grpcx.Rule{Target: sponsored.ErrBidTooHigh, Code: codes.InvalidArgument, Reason: "AD_BID_TOO_HIGH", Domain: errorDomain},
		grpcx.Rule{Target: sponsored.ErrBudgetTooHigh, Code: codes.InvalidArgument, Reason: "AD_BUDGET_TOO_HIGH", Domain: errorDomain},
		grpcx.Rule{Target: sponsored.ErrBudgetBelowBid, Code: codes.InvalidArgument, Reason: "AD_BUDGET_BELOW_BID", Domain: errorDomain},
		grpcx.Rule{Target: sponsored.ErrInvalidAdCampaign, Code: codes.InvalidArgument, Message: "invalid ad campaign"},
		grpcx.Rule{Target: store.ErrAdCampaignNotFound, Code: codes.NotFound, Message: "ad campaign not found"},
		grpcx.Rule{Target: store.ErrAdCampaignEnded, Code: codes.FailedPrecondition, Reason: "AD_CAMPAIGN_ENDED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrAdBudgetSpent, Code: codes.FailedPrecondition, Reason: "AD_BUDGET_SPENT", Domain: errorDomain},
		grpcx.Rule{Target: subscription.ErrInvalidSubscription, Code: codes.InvalidArgument, Message: "invalid subscription"},
		grpcx.Rule{Target: subscription.ErrInsufficientBalance, Code: codes.FailedPrecondition, Message: "insufficient withdrawable balance", Reason: "SUBSCRIPTION_BALANCE_SHORT", Domain: errorDomain},
		grpcx.Rule{Target: subscription.ErrPaymentUnavailable, Code: codes.Unavailable, Message: "payment service unavailable"},
		grpcx.Rule{Target: subscription.ErrNoPaidPlan, Code: codes.FailedPrecondition, Message: "seller has no paid plan", Reason: "NO_PAID_PLAN", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrPlanNotFound, Code: codes.NotFound, Message: "plan not found"},
		grpcx.Rule{Target: listing.ErrNotFound, Code: codes.InvalidArgument, Reason: "LISTING_NOT_FOUND", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrNotOwner, Code: codes.PermissionDenied, Reason: "LISTING_NOT_OWNED", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrLookupFailed, Code: codes.Unavailable},
	)
	if err != nil {
		panic(err)
	}
	return t
}

func fail(ctx context.Context, logger *slog.Logger, err error) error {
	if errors.Is(err, auditx.ErrUnavailable) {
		st := status.New(codes.Unavailable, status.Convert(err).Message())
		withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: "AUDIT_UNAVAILABLE"})
		if derr == nil {
			return withInfo.Err()
		}
		return st.Err()
	}
	origErr := err
	err = grpcx.Status(ctx, logger, err, errTable)
	if errors.Is(origErr, flashsale.ErrInvalidCampaign) {
		err = withMessage(err, origErr.Error())
	}
	if metadata := refusal.Metadata(origErr); metadata != nil {
		err = withMetadata(err, metadata)
	}
	if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable && errors.Is(origErr, listing.ErrLookupFailed) {
		if withInfo, derr := status.New(codes.Unavailable, st.Message()).WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: "LISTING_UNAVAILABLE"}); derr == nil {
			return withInfo.Err()
		}
	}
	return err
}

func withMessage(err error, message string) error {
	p := status.Convert(err).Proto()
	p.Message = message
	return status.ErrorProto(p)
}

func withMetadata(err error, metadata map[string]string) error {
	st := status.Convert(err)
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			info.Metadata = metadata
			if out, derr := status.New(st.Code(), st.Message()).WithDetails(info); derr == nil {
				return out.Err()
			}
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

func requireSeller(ctx context.Context) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !p.HasScope(scopeListingWrite) {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "seller role required")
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

func planToProto(p store.Plan) (*promotionv1.Plan, error) {
	limits, err := limitsToProto(p.Tier, p.Limits)
	if err != nil {
		return nil, err
	}
	return &promotionv1.Plan{
		Id:       p.ID,
		Name:     promotionv1.PlanTier(p.Tier),
		Price:    p.Price,
		Limits:   limits,
		TermDays: p.TermDays,
	}, nil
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
