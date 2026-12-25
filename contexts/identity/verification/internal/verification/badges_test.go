package verification_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
)

func TestBadgeLimitCountsTheIdsAsSentAndBadgesKeepTheRequestOrder(t *testing.T) {
	distinct := make([]string, 49)
	for i := range distinct {
		distinct[i] = fmt.Sprintf("seller_%02d", i)
	}
	for name, tc := range map[string]struct {
		ids  []string
		want []string
		err  error
	}{
		"one id 51 times":        {ids: slices.Repeat([]string{"seller_1"}, 51), err: verification.ErrInvalidIDs},
		"only blank ids":         {ids: []string{"", ""}, err: verification.ErrInvalidIDs},
		"blank and one id":       {ids: []string{"", "seller_1"}, want: []string{"seller_1"}},
		"first position wins":    {ids: []string{"c", "a", "b", "a"}, want: []string{"c", "a", "b"}},
		"49 ids and a blank one": {ids: append(slices.Clone(distinct), ""), want: distinct},
	} {
		badges, order, err := newSvc().Badges(context.Background(), tc.ids)
		if !errors.Is(err, tc.err) || !slices.Equal(order, tc.want) || len(badges) != len(tc.want) {
			t.Errorf("%s: %d badges in order %v, %v; want %v, %v", name, len(badges), order, err, tc.want, tc.err)
		}
	}
}
