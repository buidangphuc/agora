package store_test

import "testing"

func TestTheTablesKeepOnlyUpperCaseCodesAndKnownTargets(t *testing.T) {
	pool := schemaPool(t)
	for _, code := range []string{"REFa1b2c3d4", "refA", " REFA"} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO referral_codes (user_id, code) VALUES ('u', $1)`, code); err == nil {
			t.Errorf("code %q was stored", code)
		}
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO referral_codes (user_id, code) VALUES ('u', 'REFA1B2C3D4')`); err != nil {
		t.Errorf("REFA1B2C3D4 was refused: %v", err)
	}
	const link = `INSERT INTO share_links (short_code, target_type, target_id) VALUES ($1, $1, 't')`
	for _, target := range []string{"", "Listing", "storefront"} {
		if _, err := pool.Exec(t.Context(), link, target); err == nil {
			t.Errorf("target type %q was stored", target)
		}
	}
	for _, target := range []string{"listing", "shop", "seller", "referral"} {
		if _, err := pool.Exec(t.Context(), link, target); err != nil {
			t.Errorf("target type %q was refused: %v", target, err)
		}
	}
}
