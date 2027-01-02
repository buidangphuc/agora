package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const (
	StatusAttributed = "ATTRIBUTED"
	StatusQualified  = "QUALIFIED"
	StatusRewarded   = "REWARDED"
	StatusCapped     = "CAPPED"

	RewardPending  = "PENDING"
	RewardHeld     = "HELD"
	RewardReleased = "RELEASED"
	RewardVoid     = "VOID"

	ResolutionRelease = "RELEASE"
	ResolutionVoid    = "VOID"

	ReasonFirstOrder = "invitee_first_order"

	OutboxTable = "referral_outbox_events"
)

var (
	ErrCodeNotFound     = errors.New("referral code not found")
	ErrAlreadyRedeemed  = errors.New("user has already redeemed a referral code")
	ErrReferralNotFound = errors.New("referral not found")
	ErrRewardNotFound   = errors.New("referral reward not found")
	ErrRewardNotHeld    = errors.New("referral reward is not held")
	ErrNotRegistered    = errors.New("no registration stored for user")
	ErrSelfReferral     = errors.New("cannot redeem your own referral code")
	ErrNotEligible      = errors.New("account is not eligible to redeem a referral code")
	ErrAccountUnknown   = fmt.Errorf("%w: its registration has not arrived", ErrNotEligible)
	ErrAccountTooOld    = fmt.Errorf("%w: the account is too old", ErrNotEligible)
	ErrAlreadyPurchased = fmt.Errorf("%w: it has a completed order", ErrNotEligible)
	ErrReferrerCapped   = errors.New("referral code owner reached the lifetime cap")
	ErrUserErased       = errors.New("user is erased")
)

type Referral struct {
	ReferrerID   string
	RefereeID    string
	Code         string
	Status       string
	AttributedAt time.Time
}

type Reward struct {
	ID         string
	ReferrerID string
	RefereeID  string
	OrderID    string
	Reason     string
	Status     string
	AmountXU   int64
	CreatedAt  time.Time
	ReleaseAt  time.Time
	ReleasedAt *time.Time

	ReturnsClosedAt *time.Time
}

type HeldReward struct {
	ID         string
	ReferrerID string
	RefereeID  string
	OrderID    string
	SellerID   string
	OrderTotal int64
	AmountXU   int64
	Status     string
	Signals    []referralv1.ReferralHoldSignal
	CreatedAt  time.Time
	Resolution string
	ResolvedBy string
	ResolvedAt *time.Time
	Note       string
}

type ResolveInput struct {
	RewardID   string
	Resolution string
	AdminID    string
	Note       string
	At         time.Time
}

type RewardTotals struct {
	PendingXU  int64
	ReleasedXU int64
}

type UserRegisteredInput struct {
	EventID      string
	UserID       string
	ReferralCode string
	RegisteredAt time.Time
	At           time.Time
	LifetimeCap  int
}

type OrderCompletedInput struct {
	EventID     string
	OrderID     string
	BuyerID     string
	SellerID    string
	OrderTotal  int64
	CompletedAt time.Time
	ReleaseAt   time.Time
	At          time.Time
	RewardXU    int64
	LifetimeCap int
}

type ReturnsClosedInput struct {
	EventID        string
	OrderID        string
	ClosedAt       time.Time
	AllGoodsUndone bool
	At             time.Time
}

type ReleaseInput struct {
	At          time.Time
	DailyCap    int
	LifetimeCap int
	Location    *time.Location
	Hold        HoldLimits
}

type RedeemInput struct {
	RefereeID     string
	Code          string
	At            time.Time
	MaxAccountAge time.Duration
	LifetimeCap   int
}

type ReferralRepository interface {
	GetCodeByUser(ctx context.Context, userID string) (string, error)
	CreateCode(ctx context.Context, userID, code string) (string, error)
	OwnerOfCode(ctx context.Context, code string) (string, error)
	GetReferral(ctx context.Context, refereeID string) (Referral, error)
	RegisteredAt(ctx context.Context, userID string) (time.Time, error)
	HasCompletedOrder(ctx context.Context, buyerID string) (bool, error)
	CountReferralsByReferrer(ctx context.Context, referrerID string) (int64, error)
	RewardTotals(ctx context.Context, userID string) (RewardTotals, error)
	ListRewards(ctx context.Context, userID string, limit, offset int) ([]*referralv1.ReferralReward, error)
	GetRewardByOrder(ctx context.Context, orderID string) (Reward, error)
	ApplyUserRegistered(ctx context.Context, in UserRegisteredInput) error
	ApplyOrderCompleted(ctx context.Context, in OrderCompletedInput) error
	ApplyReturnsClosed(ctx context.Context, in ReturnsClosedInput) error
	Redeem(ctx context.Context, in RedeemInput) error
	ReleaseDue(ctx context.Context, in ReleaseInput) (int, error)
	ListHeldRewards(ctx context.Context, status string, limit, offset int) ([]HeldReward, int64, error)
	GetHeldReward(ctx context.Context, id string) (HeldReward, error)
	ResolveHeldReward(ctx context.Context, in ResolveInput) error
	PurgeProcessedEvents(ctx context.Context, before time.Time) (int64, error)
	EraseUser(ctx context.Context, userID string) error
}

func NewCode() string {
	return NormalizeCode("REF" + uuid.NewString()[:8])
}

func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func NewRewardID() string { return "rwd_" + uuid.NewString() }

func RewardReasonProto(reason string) referralv1.ReferralRewardReason {
	if reason == ReasonFirstOrder {
		return referralv1.ReferralRewardReason_REFERRAL_REWARD_REASON_INVITEE_FIRST_ORDER
	}
	return referralv1.ReferralRewardReason_REFERRAL_REWARD_REASON_UNSPECIFIED
}

func RewardStatusProto(status string) referralv1.ReferralRewardStatus {
	switch status {
	case RewardPending:
		return referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_PENDING
	case RewardHeld:
		return referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_HELD
	case RewardReleased:
		return referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_RELEASED
	case RewardVoid:
		return referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_VOID
	}
	return referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_UNSPECIFIED
}

func RejectReason(err error) (referralv1.ReferralRejectReason, bool) {
	switch {
	case errors.Is(err, ErrCodeNotFound):
		return referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_UNKNOWN_CODE, true
	case errors.Is(err, ErrSelfReferral):
		return referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_SELF_REFERRAL, true
	case errors.Is(err, ErrReferrerCapped):
		return referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_REFERRER_CAPPED, true
	}
	return referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_UNSPECIFIED, false
}

func DayBounds(at time.Time, loc *time.Location) (time.Time, time.Time) {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := at.In(loc).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 0, 1)
}
