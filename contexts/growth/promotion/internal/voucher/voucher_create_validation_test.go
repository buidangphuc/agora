package voucher

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

var validationT0 = time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)

type createCase struct {
	name    string
	mod     func(*CreateVoucherParams)
	field   string
	refused bool
}

func runCreateCases(t *testing.T, cases []createCase) {
	t.Helper()
	for _, shop := range []bool{false, true} {
		for i, tc := range cases {
			w := &recordingAuditWriter{}
			svc, mem, events := newAuditedVoucherSvc(t, w, &callLog{})
			p := platformParams("VAL")
			if shop {
				p = shopAdminParams("VAL")
			}
			tc.mod(&p)
			_, err := svc.CreateVoucher(t.Context(), p)
			if tc.refused {
				if !errors.Is(err, ErrInvalidVoucher) || !strings.Contains(err.Error(), tc.field) {
					t.Fatalf("shop=%v case %d (%s): err = %v, want ErrInvalidVoucher naming %q", shop, i, tc.name, err, tc.field)
				}
				assertVoucherAbsent(t, mem, "VAL")
				if n := len(w.got()); n != 0 {
					t.Fatalf("shop=%v case %d (%s): audit events = %d, want 0", shop, i, tc.name, n)
				}
				if events.count() != 0 {
					t.Fatalf("shop=%v case %d (%s): outbox rows = %d, want 0", shop, i, tc.name, events.count())
				}
				continue
			}
			if err != nil {
				t.Fatalf("shop=%v case %d (%s): %v", shop, i, tc.name, err)
			}
			if _, err := mem.GetByCode(t.Context(), "VAL"); err != nil {
				t.Fatalf("shop=%v case %d (%s): voucher not stored: %v", shop, i, tc.name, err)
			}
		}
	}
}

func TestCreateVoucherRefusesNegativeQuota(t *testing.T) {
	runCreateCases(t, []createCase{
		{"negative", func(p *CreateVoucherParams) { p.Quota = -1 }, "quota", true},
		{"zero is unlimited", func(p *CreateVoucherParams) { p.Quota = 0 }, "", false},
		{"one", func(p *CreateVoucherParams) { p.Quota = 1 }, "", false},
	})
}

func TestCreateVoucherPercentBounds(t *testing.T) {
	set := func(v int64) func(*CreateVoucherParams) {
		return func(p *CreateVoucherParams) { p.DiscountType, p.DiscountValue = discountTypePercent, v }
	}
	runCreateCases(t, []createCase{
		{"zero", set(0), "discount_value", true},
		{"101", set(101), "discount_value", true},
		{"one", set(1), "", false},
		{"hundred", set(100), "", false},
	})
}

func TestCreateVoucherRefusesUnspecifiedDiscountType(t *testing.T) {
	runCreateCases(t, []createCase{
		{"unspecified", func(p *CreateVoucherParams) { p.DiscountType = 0 }, "discount_type", true},
		{"fixed", func(p *CreateVoucherParams) { p.DiscountType = discountTypeFixed }, "", false},
	})
}

func TestCreateVoucherEndsNotAfterStartsRefused(t *testing.T) {
	window := func(d time.Duration) func(*CreateVoucherParams) {
		return func(p *CreateVoucherParams) { p.StartsAt, p.EndsAt = validationT0, validationT0.Add(d) }
	}
	runCreateCases(t, []createCase{
		{"one second before", window(-time.Second), "ends_at", true},
		{"equal", window(0), "ends_at", true},
		{"one second after", window(time.Second), "", false},
		{"no end", func(p *CreateVoucherParams) { p.StartsAt = validationT0 }, "", false},
	})
}

func TestCreateVoucherRefusesNonPositiveDiscountValue(t *testing.T) {
	set := func(v int64) func(*CreateVoucherParams) {
		return func(p *CreateVoucherParams) { p.DiscountType, p.DiscountValue = discountTypeFixed, v }
	}
	runCreateCases(t, []createCase{
		{"zero", set(0), "discount_value", true},
		{"negative", set(-1), "discount_value", true},
		{"one", set(1), "", false},
	})
}

func TestCreateVoucherRefusesNegativeMinSpend(t *testing.T) {
	runCreateCases(t, []createCase{
		{"negative", func(p *CreateVoucherParams) { p.MinSpend = -1 }, "min_spend", true},
		{"zero", func(p *CreateVoucherParams) { p.MinSpend = 0 }, "", false},
	})
}

func TestCreateVoucherRefusesNegativeMaxDiscount(t *testing.T) {
	runCreateCases(t, []createCase{
		{"negative", func(p *CreateVoucherParams) { p.MaxDiscount = -1 }, "max_discount", true},
		{"zero is uncapped", func(p *CreateVoucherParams) { p.MaxDiscount = 0 }, "", false},
		{"one", func(p *CreateVoucherParams) { p.MaxDiscount = 1 }, "", false},
	})
}

func TestCreateVoucherInvalidTermsBeforeDuplicateCheck(t *testing.T) {
	svc, _, _ := newVoucherSvc(t)
	if _, err := svc.CreateVoucher(t.Context(), platformParams("DUPV")); err != nil {
		t.Fatal(err)
	}
	p := platformParams("DUPV")
	p.Quota = -1
	if _, err := svc.CreateVoucher(t.Context(), p); !errors.Is(err, ErrInvalidVoucher) || errors.Is(err, store.ErrDuplicateCode) {
		t.Fatalf("err = %v, want ErrInvalidVoucher before the duplicate check", err)
	}
}
