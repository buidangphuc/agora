package order

import (
	"math/big"
	"testing"

	"pgregory.net/rapid"
)

type bundleSplit struct {
	prices      []int64
	sum         int64
	bundlePrice int64
	qty         int32
}

func drawBundleSplit(t *rapid.T, maxPrice int64) bundleSplit {
	b := bundleSplit{prices: rapid.SliceOfN(rapid.Int64Range(1, maxPrice), 2, 10).Draw(t, "prices")}
	for _, p := range b.prices {
		b.sum += p
	}
	b.bundlePrice = rapid.Int64Range(1, b.sum-1).Draw(t, "bundlePrice")
	b.qty = rapid.Int32Range(1, maxBundleQuantity).Draw(t, "quantity")
	return b
}

func requireBundleSharesFollowThePrices(t *rapid.T, b bundleSplit) {
	shares := allocateBundleDiscount(b.prices, b.sum, b.bundlePrice, b.qty)
	if len(shares) != len(b.prices) {
		t.Fatalf("shares = %d, want one per listing (%d)", len(shares), len(b.prices))
	}
	discount := new(big.Int).Mul(big.NewInt(b.sum-b.bundlePrice), big.NewInt(int64(b.qty)))
	total := new(big.Int)
	for i, share := range shares {
		total.Add(total, big.NewInt(share))
		if share < 0 {
			t.Fatalf("share %d of a listing priced %d is negative: %d", i, b.prices[i], share)
		}
		exact := new(big.Rat).SetFrac(new(big.Int).Mul(discount, big.NewInt(b.prices[i])), big.NewInt(b.sum))
		diff := new(big.Rat).Sub(new(big.Rat).SetInt64(share), exact)
		if diff.Abs(diff).Cmp(new(big.Rat).SetInt64(int64(len(shares)))) >= 0 {
			t.Fatalf("share %d = %d, exact pro-rata share %s", i, share, exact.FloatString(2))
		}
	}
	if total.Cmp(discount) != 0 {
		t.Fatalf("shares sum to %s, want the bundle discount %s", total, discount)
	}
}

func TestBundleDiscountSharesFollowThePricesUpTo90MillionVND(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		requireBundleSharesFollowThePrices(t, drawBundleSplit(t, 90_000_000))
	})
}

func TestBundleDiscountSharesFollowThePricesForEveryListingPrice(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		requireBundleSharesFollowThePrices(t, drawBundleSplit(t, 1_000_000_000_000))
	})
}

func TestBundleDiscountShareNeverExceedsItsLineValue(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		b := drawBundleSplit(t, 90_000_000)
		for i, share := range allocateBundleDiscount(b.prices, b.sum, b.bundlePrice, b.qty) {
			if line := b.prices[i] * int64(b.qty); share > line {
				t.Fatalf("share %d = %d exceeds its line value %d", i, share, line)
			}
		}
	})
}
