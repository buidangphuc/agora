package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

func TestTheChecksOfAShopMatchTheGoRules(t *testing.T) {
	_, pool := open(t)
	insert := func(id string, suspended bool, code, note, ward string) error {
		_, err := pool.Exec(context.Background(), `INSERT INTO shops (shop_id, owner_id, name, slug, suspended, suspend_reason_code, suspend_reason, province_code, ward_code, created_at, updated_at)
			VALUES ($1, $1, 'n', $1, $2, $3, $4, 1, $5, now(), now())`, id, suspended, code, note, ward)
		return err
	}
	for i, code := range shop.SuspendCodes {
		if err := insert(string(rune('a'+i)), true, string(code), "note", "00004"); err != nil {
			t.Errorf("code %q is refused: %v", code, err)
		}
	}
	for name, err := range map[string]error{
		"an unknown code":              insert("u", true, "nope", "n", "00004"),
		"suspended without a code":     insert("v", true, "", "n", "00004"),
		"a code on an active shop":     insert("w", false, "fraud", "n", "00004"),
		"other without a note":         insert("x", true, "other", "", "00004"),
		"a ward that is no ward code":  insert("y", false, "", "", "4"),
		"a ward with a letter in five": insert("z", false, "", "", "0000a"),
	} {
		if err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
