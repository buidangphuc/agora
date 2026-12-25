package order_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
)

func TestEverySpellingOfAMajorCityGetsTheCityFeeAndTwoDays(t *testing.T) {
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	s := newSvc(t, nil, nil, nil, nil, nil, nil, nil, order.WithClock(func() time.Time { return now }))
	for _, tc := range []struct {
		fee    int64
		days   int32
		cities []string
	}{
		{20000, 2, []string{
			"TP. HCM", "tp hcm", "TP.HCM", "Thành phố Hồ Chí Minh", "hồ chí minh", "HỒ CHÍ MINH",
			"hà nội", "HÀ NỘI", "Thành phố Hà Nội", "HN", "tp. hn",
		}},
		{35000, 4, []string{"Đà Nẵng", "Cần Thơ", "Thanh Hóa", "Bắc Ninh", "Hà Nam"}},
	} {
		for _, city := range tc.cities {
			t.Run(city, func(t *testing.T) {
				fee, free, _, days, eta := s.CalculateShippingFee(city, 499999)
				if fee != tc.fee || free || days != tc.days || !eta.Equal(now.AddDate(0, 0, int(tc.days))) {
					t.Errorf("below the free limit: fee %d, free %v, %d days, eta %v; want %d and %d days", fee, free, days, eta, tc.fee, tc.days)
				}
				if fee, free, _, days, _ := s.CalculateShippingFee(city, 500000); fee != 0 || !free || days != tc.days {
					t.Errorf("at the free limit: fee %d, free %v, %d days; want free in %d days", fee, free, days, tc.days)
				}
			})
		}
	}
}
