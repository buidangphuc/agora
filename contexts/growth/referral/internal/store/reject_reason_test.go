package store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestRejectReasonRejectsOnlyDomainRefusals(t *testing.T) {
	const (
		unspecified = referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_UNSPECIFIED
		unknownCode = referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_UNKNOWN_CODE
		self        = referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_SELF_REFERRAL
		capped      = referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_REFERRER_CAPPED
	)
	for name, tc := range map[string]struct {
		err      error
		reason   referralv1.ReferralRejectReason
		rejected bool
	}{
		"unknown code":         {store.ErrCodeNotFound, unknownCode, true},
		"self referral":        {store.ErrSelfReferral, self, true},
		"capped referrer":      {store.ErrReferrerCapped, capped, true},
		"wrapped refusal":      {fmt.Errorf("lock: %w", store.ErrReferrerCapped), capped, true},
		"database error":       {errors.New("db down"), unspecified, false},
		"deadline":             {context.DeadlineExceeded, unspecified, false},
		"account not eligible": {store.ErrNotEligible, unspecified, false},
	} {
		t.Run(name, func(t *testing.T) {
			reason, rejected := store.RejectReason(tc.err)
			if reason != tc.reason || rejected != tc.rejected {
				t.Errorf("RejectReason(%v) = %v, %v; want %v, %v", tc.err, reason, rejected, tc.reason, tc.rejected)
			}
		})
	}
}
