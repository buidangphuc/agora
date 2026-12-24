package referral_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/referral"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

type partlyFailingRepo struct {
	*fake.InMemoryReferralRepo
	getCodeErr, countErr, totalsErr, listErr error
	createCalls                              int
}

func (r *partlyFailingRepo) GetCodeByUser(ctx context.Context, user string) (string, error) {
	if r.getCodeErr != nil {
		return "", r.getCodeErr
	}
	return r.InMemoryReferralRepo.GetCodeByUser(ctx, user)
}

func (r *partlyFailingRepo) CreateCode(ctx context.Context, user, code string) (string, error) {
	r.createCalls++
	return r.InMemoryReferralRepo.CreateCode(ctx, user, code)
}

func (r *partlyFailingRepo) CountReferralsByReferrer(ctx context.Context, user string) (int64, error) {
	if r.countErr != nil {
		return 0, r.countErr
	}
	return r.InMemoryReferralRepo.CountReferralsByReferrer(ctx, user)
}

func (r *partlyFailingRepo) RewardTotals(ctx context.Context, user string) (store.RewardTotals, error) {
	if r.totalsErr != nil {
		return store.RewardTotals{}, r.totalsErr
	}
	return r.InMemoryReferralRepo.RewardTotals(ctx, user)
}

func (r *partlyFailingRepo) ListRewards(ctx context.Context, user string, limit, offset int) ([]*referralv1.ReferralReward, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.InMemoryReferralRepo.ListRewards(ctx, user, limit, offset)
}

func newPartlyFailing() *partlyFailingRepo {
	return &partlyFailingRepo{InMemoryReferralRepo: fake.NewInMemoryReferralRepo()}
}

func TestSummaryWithAFailedReadIsAnErrorNotAZeroBalance(t *testing.T) {
	boom := errors.New("db down")
	for name, fail := range map[string]func(*partlyFailingRepo){
		"code":   func(r *partlyFailingRepo) { r.getCodeErr = boom },
		"count":  func(r *partlyFailingRepo) { r.countErr = boom },
		"totals": func(r *partlyFailingRepo) { r.totalsErr = boom },
	} {
		repo := newPartlyFailing()
		fail(repo)
		if got, err := referral.NewService(repo).GetMyReferral(context.Background(), "alice"); !errors.Is(err, boom) || got != nil {
			t.Errorf("%s: GetMyReferral = %+v, %v; want only the store error", name, got, err)
		}
	}
}

func TestFailedCodeLookupMintsNoCode(t *testing.T) {
	repo := newPartlyFailing()
	repo.getCodeErr = errors.New("db down")
	if code, err := referral.NewService(repo).CreateCode(context.Background(), "alice"); !errors.Is(err, repo.getCodeErr) || code != "" {
		t.Errorf("CreateCode = %q, %v; want only the store error", code, err)
	}
	if repo.createCalls != 0 {
		t.Errorf("%d codes were minted after a failed lookup", repo.createCalls)
	}
}

func TestConcurrentCodeCreationReturnsTheStoredCode(t *testing.T) {
	repo := newPartlyFailing()
	if _, err := repo.InMemoryReferralRepo.CreateCode(context.Background(), "alice", "REFwinner1"); err != nil {
		t.Fatal(err)
	}
	repo.getCodeErr = store.ErrCodeNotFound
	if code, err := referral.NewService(repo).CreateCode(context.Background(), "alice"); err != nil || code != "REFwinner1" {
		t.Errorf("CreateCode = %q, %v; want the stored REFwinner1", code, err)
	}
}

func TestFailedRewardListHasNoCursor(t *testing.T) {
	repo := newPartlyFailing()
	repo.listErr = errors.New("db down")
	rewards, cursor, err := referral.NewService(repo).ListRewards(context.Background(), "alice", nil)
	if !errors.Is(err, repo.listErr) || rewards != nil || cursor != "" {
		t.Errorf("ListRewards = %v, %q, %v; want only the store error", rewards, cursor, err)
	}
}
