package store_test

import (
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func TestTheStatusColumnsKeepOnlyTheStatusesOfTheGoLists(t *testing.T) {
	pool := newTestPool(t)
	quoted := regexp.MustCompile(`'([^']*)'::`)
	numbers := regexp.MustCompile(`\b\d+\b`)
	ads := make([]string, 0, len(store.AdCampaignStatuses))
	for _, s := range store.AdCampaignStatuses {
		ads = append(ads, strconv.Itoa(int(s)))
	}
	for constraint, want := range map[string][]string{
		"voucher_reservations_status_check":     store.ReservationStatuses,
		"flash_sale_holds_status_check":         store.FlashHoldStatuses,
		"seller_subscriptions_status_check":     store.SubscriptionStatuses,
		"promotion_account_status_status_check": store.AccountStatuses,
		"promotion_shop_status_status_check":    store.ShopStatuses,
		"new_user_voucher_state_verdict_check":  store.NewUserVerdicts,
		"ad_campaigns_status_check":             ads,
	} {
		var def string
		if err := pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, constraint).Scan(&def); err != nil {
			t.Errorf("%s: %v", constraint, err)
			continue
		}
		var got []string
		if constraint == "ad_campaigns_status_check" {
			got = numbers.FindAllString(def, -1)
		} else {
			for _, m := range quoted.FindAllStringSubmatch(def, -1) {
				got = append(got, m[1])
			}
		}
		slices.Sort(got)
		sorted := slices.Sorted(slices.Values(want))
		if !slices.Equal(got, sorted) {
			t.Errorf("%s allows %q, the Go list is %q", constraint, got, sorted)
		}
	}
}

func TestTheVoucherTableKeepsOnlyCodesOfLettersAndDigits(t *testing.T) {
	pool := newTestPool(t)
	for i, code := range []string{"AB", "SAVE-10", "SAVE 10", "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456"} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ($1, $2)`, "v-bad"+strconv.Itoa(i), code); err == nil {
			t.Errorf("code %q was stored", code)
		}
	}
}
