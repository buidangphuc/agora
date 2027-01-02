package referral

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const maxNoteRunes = 500

var (
	ErrEmptyRewardID     = errors.New("reward_id is required")
	ErrInvalidStatus     = errors.New("status is not supported")
	ErrInvalidResolution = errors.New("resolution must be RELEASE or VOID")
	ErrInvalidNote       = errors.New("note must have 1 to 500 characters")
	ErrRewardNotFound    = errors.New("referral reward not found")
	ErrRewardNotHeld     = errors.New("referral reward is not held")
)

var reviewStatuses = map[referralv1.ReferralRewardStatus]string{
	referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_UNSPECIFIED: store.RewardHeld,
	referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_HELD:        store.RewardHeld,
	referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_PENDING:     store.RewardPending,
	referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_RELEASED:    store.RewardReleased,
	referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_VOID:        store.RewardVoid,
}

var resolutions = map[referralv1.ReferralRewardResolution]string{
	referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_RELEASE: store.ResolutionRelease,
	referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_VOID:    store.ResolutionVoid,
}

func (s *Service) ListHeldRewards(ctx context.Context, status referralv1.ReferralRewardStatus, page *commonv1.PageRequest) ([]store.HeldReward, string, int64, error) {
	name, ok := reviewStatuses[status]
	if !ok {
		return nil, "", 0, ErrInvalidStatus
	}
	limit, offset := decodePage(page)
	rows, total, err := s.repo.ListHeldRewards(ctx, name, limit, offset)
	if err != nil {
		return nil, "", 0, err
	}
	next := ""
	if int64(offset+len(rows)) < total && len(rows) > 0 {
		next = encodeCursor(offset + len(rows))
	}
	return rows, next, total, nil
}

func (s *Service) ResolveHeldReward(ctx context.Context, adminID, rewardID string, resolution referralv1.ReferralRewardResolution, note string) (store.HeldReward, error) {
	if rewardID == "" {
		return store.HeldReward{}, ErrEmptyRewardID
	}
	name, ok := resolutions[resolution]
	if !ok {
		return store.HeldReward{}, ErrInvalidResolution
	}
	note = strings.TrimSpace(note)
	if note == "" || utf8.RuneCountInString(note) > maxNoteRunes {
		return store.HeldReward{}, ErrInvalidNote
	}
	held, err := s.repo.GetHeldReward(ctx, rewardID)
	if err != nil {
		return store.HeldReward{}, reviewError(err)
	}
	if held.Status != store.RewardHeld {
		return store.HeldReward{}, ErrRewardNotHeld
	}
	signals := make([]string, len(held.Signals))
	for i, signal := range held.Signals {
		signals[i] = enumtext.Of(signal)
	}
	err = s.audit.Do(ctx, auditx.Event{
		ActorID:    adminID,
		Action:     auditx.ActionReferralRewardResolve,
		TargetType: auditx.TargetReferralReward,
		TargetID:   rewardID,
		Metadata: map[string]string{
			"resolution": enumtext.Of(resolution), "signals": strings.Join(signals, ","), "note": note,
			"about_user_ids": strings.Join([]string{held.ReferrerID, held.RefereeID, held.SellerID}, ","),
		},
	}, func(ctx context.Context) error {
		return s.repo.ResolveHeldReward(ctx, store.ResolveInput{RewardID: rewardID, Resolution: name, AdminID: adminID, Note: note, At: s.now()})
	})
	if err != nil {
		return store.HeldReward{}, reviewError(err)
	}
	held, err = s.repo.GetHeldReward(ctx, rewardID)
	return held, reviewError(err)
}

func reviewError(err error) error {
	switch {
	case errors.Is(err, store.ErrRewardNotFound):
		return ErrRewardNotFound
	case errors.Is(err, store.ErrRewardNotHeld):
		return ErrRewardNotHeld
	case errors.Is(err, store.ErrUserErased):
		return ErrUserErased
	}
	return err
}
