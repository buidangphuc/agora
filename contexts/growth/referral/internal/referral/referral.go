package referral

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

var (
	ErrEmptyUser       = errors.New("user id is required")
	ErrEmptyCode       = errors.New("code is required")
	ErrCodeNotFound    = errors.New("referral code not found")
	ErrSelfReferral    = errors.New("cannot redeem your own referral code")
	ErrAlreadyRedeemed = errors.New("user has already redeemed a referral code")
	ErrNotEligible     = errors.New("account is not eligible to redeem a referral code")
	ErrAccountUnknown  = fmt.Errorf("%w: its registration has not arrived", ErrNotEligible)
	ErrAlreadyBought   = fmt.Errorf("%w: it has a completed order", ErrNotEligible)
	ErrReferrerCapped  = errors.New("referral code owner reached the lifetime cap")
	ErrUserErased      = errors.New("user is erased")
)

type Service struct {
	repo  store.ReferralRepository
	cfg   Config
	now   func() time.Time
	audit *auditx.Gate
}

func NewService(repo store.ReferralRepository, opts ...Option) *Service {
	s := newSettings(opts)
	return &Service{repo: repo, cfg: s.cfg, now: s.now, audit: s.audit}
}

func (s *Service) CreateCode(ctx context.Context, userID string) (string, error) {
	if userID == "" {
		return "", ErrEmptyUser
	}
	if existing, err := s.repo.GetCodeByUser(ctx, userID); err == nil {
		return existing, nil
	} else if !errors.Is(err, store.ErrCodeNotFound) {
		return "", err
	}
	code, err := s.repo.CreateCode(ctx, userID, store.NewCode())
	if errors.Is(err, store.ErrUserErased) {
		return "", ErrUserErased
	}
	return code, err
}

type MyReferral struct {
	Code         string
	InvitedCount int64
	RewardsTotal int64
	PendingXU    int64
	ReleasedXU   int64
}

func (s *Service) GetMyReferral(ctx context.Context, userID string) (*MyReferral, error) {
	if userID == "" {
		return nil, ErrEmptyUser
	}
	code, err := s.CreateCode(ctx, userID)
	if err != nil {
		return nil, err
	}
	invited, err := s.repo.CountReferralsByReferrer(ctx, userID)
	if err != nil {
		return nil, err
	}
	totals, err := s.repo.RewardTotals(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &MyReferral{
		Code:         code,
		InvitedCount: invited,
		RewardsTotal: totals.ReleasedXU,
		PendingXU:    totals.PendingXU,
		ReleasedXU:   totals.ReleasedXU,
	}, nil
}

func (s *Service) RedeemMaxAccountAge() time.Duration { return s.cfg.RedeemMaxAccountAge }

func (s *Service) Redeem(ctx context.Context, refereeID, code string) error {
	if refereeID == "" {
		return ErrEmptyUser
	}
	code = store.NormalizeCode(code)
	if code == "" {
		return ErrEmptyCode
	}
	err := s.repo.Redeem(ctx, store.RedeemInput{
		RefereeID:     refereeID,
		Code:          code,
		At:            s.now(),
		MaxAccountAge: s.cfg.RedeemMaxAccountAge,
		LifetimeCap:   s.cfg.LifetimeCap,
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrCodeNotFound):
		return ErrCodeNotFound
	case errors.Is(err, store.ErrSelfReferral):
		return ErrSelfReferral
	case errors.Is(err, store.ErrAlreadyRedeemed):
		return ErrAlreadyRedeemed
	case errors.Is(err, store.ErrAccountUnknown), errors.Is(err, store.ErrNotRegistered):
		return ErrAccountUnknown
	case errors.Is(err, store.ErrAlreadyPurchased):
		return ErrAlreadyBought
	case errors.Is(err, store.ErrNotEligible):
		return ErrNotEligible
	case errors.Is(err, store.ErrReferrerCapped):
		return ErrReferrerCapped
	case errors.Is(err, store.ErrUserErased):
		return ErrUserErased
	}
	return err
}

func (s *Service) ListRewards(ctx context.Context, userID string, page *referralv1.ListReferralRewardsRequest) ([]*referralv1.ReferralReward, string, error) {
	if userID == "" {
		return nil, "", ErrEmptyUser
	}
	limit, offset := decodePage(page.GetPage())
	rewards, err := s.repo.ListRewards(ctx, userID, limit+1, offset)
	if err != nil {
		return nil, "", err
	}
	nextCursor := ""
	if len(rewards) > limit {
		rewards = rewards[:limit]
		nextCursor = encodeCursor(offset + limit)
	}
	return rewards, nextCursor, nil
}
