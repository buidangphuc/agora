package voucher

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

// CreateVoucherParams is the validated input for CreateVoucher. SellerID is set by
// the caller for shop-scoped vouchers (derived from the authenticated seller
// principal — CreateVoucherRequest carries no seller_id on the wire).
type CreateVoucherParams struct {
	Code          string
	Scope         int32
	SellerID      string
	DiscountType  int32
	DiscountValue int64
	MinSpend      int64
	MaxDiscount   int64
	Quota         int64
	StartsAt      time.Time
	EndsAt        time.Time
	PerUserLimit  int32
	NewUserOnly   bool

	// AuditActorID is the verified admin id written as the audit actor_id.
	AuditActorID string

	// AuditAdmin marks a shop-scoped voucher created by an admin; it must be audited.
	AuditAdmin bool
}

// ErrInvalidVoucher is returned for malformed CreateVoucher input.
var ErrInvalidVoucher = errors.New("invalid voucher")

func invalid(why string) error { return fmt.Errorf("%w: %s", ErrInvalidVoucher, why) }

var (
	ErrCodeFormat          = invalid("code must be 3 to 32 letters A-Z or digits")
	ErrPerUserLimitRange   = invalid("per_user_limit is out of range")
	ErrNegativeQuota       = invalid("quota must not be negative")
	ErrQuotaNotPositive    = invalid("quota must be positive")
	ErrQuotaUnlimited      = invalid("an unlimited voucher cannot get a quota")
	ErrQuotaBelowCurrent   = invalid("quota cannot be lowered")
	ErrDiscountTypeMissing = invalid("discount_type is required")
	ErrDiscountNotPositive = invalid("discount_value must be positive")
	ErrPercentAboveMax     = invalid("discount_value of a percent discount must be between 1 and 100")
	ErrNegativeMinSpend    = invalid("min_spend must not be negative")
	ErrNegativeMaxDiscount = invalid("max_discount must not be negative")
	ErrEndsBeforeStart     = invalid("ends_at must be after starts_at")
	ErrEndsInPast          = invalid("ends_at must be in the future")
	ErrNewUserRulesFixed   = invalid("a new-user voucher cannot change its per-user rules")
	ErrNothingToChange     = invalid("nothing to change")
)

const (
	MinCodeLength = 3
	MaxCodeLength = 32
	maxPercent    = 100
)

var codePattern = regexp.MustCompile(fmt.Sprintf(`^[A-Z0-9]{%d,%d}$`, MinCodeLength, MaxCodeLength))

func checkPerUserLimit(n int32) error {
	if n < 0 || n > maxPerUserLimit {
		return refusal.With(ErrPerUserLimitRange, map[string]string{"max": refusal.Number(maxPerUserLimit)})
	}
	return nil
}

func checkTerms(p CreateVoucherParams) error {
	if p.Quota < 0 {
		return ErrNegativeQuota
	}
	if p.DiscountType != discountTypePercent && p.DiscountType != discountTypeFixed {
		return ErrDiscountTypeMissing
	}
	if p.DiscountValue <= 0 {
		return ErrDiscountNotPositive
	}
	if p.DiscountType == discountTypePercent && p.DiscountValue > maxPercent {
		return refusal.With(ErrPercentAboveMax, map[string]string{"max": refusal.Number(maxPercent)})
	}
	if p.MinSpend < 0 {
		return ErrNegativeMinSpend
	}
	if p.MaxDiscount < 0 {
		return ErrNegativeMaxDiscount
	}
	if !p.StartsAt.IsZero() && !p.EndsAt.IsZero() && !p.EndsAt.After(p.StartsAt) {
		return ErrEndsBeforeStart
	}
	return nil
}

func addPerUserMeta(meta map[string]string, hasLimit bool, limit int32, newUserOnly bool) {
	if hasLimit {
		meta["per_user_limit"] = strconv.FormatInt(int64(limit), 10)
	}
	if newUserOnly {
		meta["new_user_only"] = "true"
	}
}

func (s *Service) CreateVoucher(ctx context.Context, p CreateVoucherParams) (store.Voucher, error) {
	p.Code = normalizeCode(p.Code)
	if !codePattern.MatchString(p.Code) {
		return store.Voucher{}, refusal.With(ErrCodeFormat, map[string]string{
			"min_length": refusal.Number(MinCodeLength), "max_length": refusal.Number(MaxCodeLength),
		})
	}
	if err := checkPerUserLimit(p.PerUserLimit); err != nil {
		return store.Voucher{}, err
	}
	if err := checkTerms(p); err != nil {
		return store.Voucher{}, err
	}
	if _, err := s.vouchers.GetByCode(ctx, p.Code); err == nil {
		return store.Voucher{}, store.ErrDuplicateCode
	} else if !errors.Is(err, store.ErrVoucherNotFound) {
		return store.Voucher{}, err
	}
	v := store.Voucher{
		Code:          p.Code,
		Scope:         p.Scope,
		SellerID:      p.SellerID,
		DiscountType:  p.DiscountType,
		DiscountValue: p.DiscountValue,
		MinSpend:      p.MinSpend,
		MaxDiscount:   p.MaxDiscount,
		Quota:         p.Quota,
		StartsAt:      p.StartsAt,
		EndsAt:        p.EndsAt,
		PerUserLimit:  p.PerUserLimit,
		NewUserOnly:   p.NewUserOnly,
		Kind:          store.VoucherKindStandard,
	}
	var created store.Voucher
	insert := func(ctx context.Context) error {
		var err error
		created, err = s.vouchers.Create(ctx, v)
		return err
	}
	if p.Scope == voucherScopeShop && !p.AuditAdmin {
		if err := insert(ctx); err != nil {
			return store.Voucher{}, err
		}
		return created, nil
	}
	ev := auditx.Event{
		ActorID:    p.AuditActorID,
		Action:     auditx.ActionVoucherPlatformCreate,
		TargetType: auditx.TargetVoucher,
		TargetID:   v.Code,
		Metadata: map[string]string{
			"discount_type": promotionv1.DiscountType(p.DiscountType).String(),
			"value":         strconv.FormatInt(p.DiscountValue, 10),
		},
	}
	addPerUserMeta(ev.Metadata, p.PerUserLimit > 0, p.PerUserLimit, p.NewUserOnly)
	if p.Scope == voucherScopeShop {
		ev.Action = auditx.ActionVoucherAdminCreate
		ev.Metadata["seller_id"] = p.SellerID
	}
	if err := s.audit.Do(ctx, ev, insert); err != nil {
		return store.Voucher{}, err
	}
	return created, nil
}

type DeactivateVoucherParams struct {
	VoucherID    string
	AuditActorID string
}

type UpdateVoucherParams struct {
	VoucherID    string
	EndsAt       *time.Time
	Quota        *int64
	PerUserLimit *int32
	NewUserOnly  *bool
	AuditActorID string
}

func (s *Service) DeactivateVoucher(ctx context.Context, p DeactivateVoucherParams) (store.Voucher, error) {
	cur, err := s.vouchers.GetByID(ctx, p.VoucherID)
	if err != nil {
		return store.Voucher{}, err
	}
	var out store.Voucher
	ev := auditx.Event{
		ActorID:    p.AuditActorID,
		Action:     auditx.ActionVoucherDeactivate,
		TargetType: auditx.TargetVoucher,
		TargetID:   cur.Code,
	}
	err = s.audit.Do(ctx, ev, func(ctx context.Context) error {
		var derr error
		out, derr = s.vouchers.Deactivate(ctx, cur.ID, s.nowFn())
		return derr
	})
	if err != nil {
		return store.Voucher{}, err
	}
	return out, nil
}

func (s *Service) UpdateVoucher(ctx context.Context, p UpdateVoucherParams) (store.Voucher, error) {
	cur, err := s.vouchers.GetByID(ctx, p.VoucherID)
	if err != nil {
		return store.Voucher{}, err
	}
	if !cur.Active {
		return store.Voucher{}, store.ErrVoucherInactive
	}
	var endsAt time.Time
	var quota int64
	changed := false
	if p.PerUserLimit != nil || p.NewUserOnly != nil {
		if cur.Kind != store.VoucherKindStandard {
			return store.Voucher{}, ErrNewUserRulesFixed
		}
		if p.PerUserLimit != nil {
			if err := checkPerUserLimit(*p.PerUserLimit); err != nil {
				return store.Voucher{}, err
			}
		}
		changed = true
	}
	if p.EndsAt != nil {
		endsAt = *p.EndsAt
		if !endsAt.After(s.nowFn()) {
			return store.Voucher{}, ErrEndsInPast
		}
		if !cur.StartsAt.IsZero() && !endsAt.After(cur.StartsAt) {
			return store.Voucher{}, ErrEndsBeforeStart
		}
		changed = true
	}
	if p.Quota != nil {
		q := *p.Quota
		if q <= 0 {
			return store.Voucher{}, ErrQuotaNotPositive
		}
		if cur.Quota <= 0 {
			return store.Voucher{}, ErrQuotaUnlimited
		}
		if q < cur.Quota || q < cur.Used {
			return store.Voucher{}, refusal.With(ErrQuotaBelowCurrent, map[string]string{"quota": refusal.Number(cur.Quota), "used": refusal.Number(cur.Used)})
		}
		if q > cur.Quota {
			quota = q
			changed = true
		}
	}
	if !changed {
		return store.Voucher{}, ErrNothingToChange
	}
	meta := map[string]string{}
	if p.EndsAt != nil {
		meta["ends_at"] = endsAt.UTC().Format(time.RFC3339)
	}
	if quota > 0 {
		meta["quota"] = strconv.FormatInt(quota, 10)
	}
	if p.PerUserLimit != nil {
		meta["per_user_limit"] = strconv.FormatInt(int64(*p.PerUserLimit), 10)
	}
	if p.NewUserOnly != nil {
		meta["new_user_only"] = strconv.FormatBool(*p.NewUserOnly)
	}
	var out store.Voucher
	ev := auditx.Event{
		ActorID:    p.AuditActorID,
		Action:     auditx.ActionVoucherUpdate,
		TargetType: auditx.TargetVoucher,
		TargetID:   cur.Code,
		Metadata:   meta,
	}
	err = s.audit.Do(ctx, ev, func(ctx context.Context) error {
		var uerr error
		out, uerr = s.vouchers.Update(ctx, cur.ID, store.VoucherUpdate{
			EndsAt: endsAt, Quota: quota, PerUserLimit: p.PerUserLimit, NewUserOnly: p.NewUserOnly,
		})
		return uerr
	})
	if err != nil {
		if errors.Is(err, store.ErrVoucherQuota) {
			latest, gerr := s.vouchers.GetByID(ctx, cur.ID)
			if gerr != nil {
				return store.Voucher{}, ErrQuotaBelowCurrent
			}
			return store.Voucher{}, refusal.With(ErrQuotaBelowCurrent, map[string]string{"quota": refusal.Number(latest.Quota), "used": refusal.Number(latest.Used)})
		}
		return store.Voucher{}, err
	}
	return out, nil
}

type DeleteVoucherParams struct {
	VoucherID    string
	AuditActorID string
}

func (s *Service) DeleteVoucher(ctx context.Context, p DeleteVoucherParams) (bool, error) {
	return s.vouchers.Delete(ctx, p.VoucherID, s.nowFn(), func(v store.Voucher, archive bool) error {
		ev := auditx.Event{
			ActorID:    p.AuditActorID,
			Action:     auditx.ActionVoucherDelete,
			TargetType: auditx.TargetVoucher,
			TargetID:   v.Code,
			Metadata:   map[string]string{"used": strconv.FormatBool(archive)},
		}
		return s.audit.Do(ctx, ev, func(context.Context) error { return nil })
	})
}

func (s *Service) DeactivateMyShopVoucher(ctx context.Context, voucherID, sellerID string) (store.Voucher, error) {
	if voucherID == "" || sellerID == "" {
		return store.Voucher{}, store.ErrNotOwner
	}
	cur, err := s.vouchers.GetByID(ctx, voucherID)
	if err != nil {
		if errors.Is(err, store.ErrVoucherNotFound) {
			return store.Voucher{}, store.ErrNotOwner
		}
		return store.Voucher{}, err
	}
	if cur.Scope != voucherScopeShop || cur.SellerID != sellerID || cur.OwnerUserID != "" {
		return store.Voucher{}, store.ErrNotOwner
	}
	return s.vouchers.Deactivate(ctx, cur.ID, s.nowFn())
}
