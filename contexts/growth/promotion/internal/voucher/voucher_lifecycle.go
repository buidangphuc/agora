package voucher

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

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

func checkPerUserLimit(n int32) error {
	if n < 0 || n > maxPerUserLimit {
		return fmt.Errorf("%w: per_user_limit must be between 0 and %d", ErrInvalidVoucher, maxPerUserLimit)
	}
	return nil
}

func checkTerms(p CreateVoucherParams) error {
	if p.Quota < 0 {
		return fmt.Errorf("%w: quota must not be negative", ErrInvalidVoucher)
	}
	if p.DiscountType != discountTypePercent && p.DiscountType != discountTypeFixed {
		return fmt.Errorf("%w: discount_type is required", ErrInvalidVoucher)
	}
	if p.DiscountValue <= 0 {
		return fmt.Errorf("%w: discount_value must be positive", ErrInvalidVoucher)
	}
	if p.DiscountType == discountTypePercent && p.DiscountValue > 100 {
		return fmt.Errorf("%w: discount_value of a percent discount must be between 1 and 100", ErrInvalidVoucher)
	}
	if p.MinSpend < 0 {
		return fmt.Errorf("%w: min_spend must not be negative", ErrInvalidVoucher)
	}
	if p.MaxDiscount < 0 {
		return fmt.Errorf("%w: max_discount must not be negative", ErrInvalidVoucher)
	}
	if !p.StartsAt.IsZero() && !p.EndsAt.IsZero() && !p.EndsAt.After(p.StartsAt) {
		return fmt.Errorf("%w: ends_at must be after starts_at", ErrInvalidVoucher)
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
	if p.Code == "" {
		return store.Voucher{}, ErrInvalidVoucher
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
			return store.Voucher{}, fmt.Errorf("%w: a new-user voucher cannot change its per-user rules", ErrInvalidVoucher)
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
			return store.Voucher{}, fmt.Errorf("%w: ends_at must be in the future", ErrInvalidVoucher)
		}
		if !cur.StartsAt.IsZero() && !endsAt.After(cur.StartsAt) {
			return store.Voucher{}, fmt.Errorf("%w: ends_at must be after starts_at", ErrInvalidVoucher)
		}
		changed = true
	}
	if p.Quota != nil {
		q := *p.Quota
		if q <= 0 {
			return store.Voucher{}, fmt.Errorf("%w: quota must be positive", ErrInvalidVoucher)
		}
		if cur.Quota <= 0 {
			return store.Voucher{}, fmt.Errorf("%w: an unlimited voucher cannot get a quota", ErrInvalidVoucher)
		}
		if q < cur.Quota || q < cur.Used {
			return store.Voucher{}, fmt.Errorf("%w: quota cannot be lowered", ErrInvalidVoucher)
		}
		if q > cur.Quota {
			quota = q
			changed = true
		}
	}
	if !changed {
		return store.Voucher{}, fmt.Errorf("%w: nothing to change", ErrInvalidVoucher)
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
			return store.Voucher{}, fmt.Errorf("%w: quota change refused", ErrInvalidVoucher)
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
	cur, err := s.vouchers.GetByID(ctx, p.VoucherID)
	if err != nil {
		return false, err
	}
	now := s.nowFn()
	if err := cur.CheckDeletable(now); err != nil {
		return false, err
	}
	archived := false
	ev := auditx.Event{
		ActorID:    p.AuditActorID,
		Action:     auditx.ActionVoucherDelete,
		TargetType: auditx.TargetVoucher,
		TargetID:   cur.Code,
		Metadata:   map[string]string{"used": strconv.FormatBool(cur.Used > 0)},
	}
	err = s.audit.Do(ctx, ev, func(ctx context.Context) error {
		var derr error
		archived, derr = s.vouchers.Delete(ctx, cur.ID, now)
		return derr
	})
	if err != nil {
		return false, err
	}
	return archived, nil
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
