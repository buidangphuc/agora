package rpc

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/objects"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "listing", map[string]testkit.FieldLimit{
		"title":             {Max: listing.MaxTitleRunes, Unit: "characters"},
		"description":       {Max: listing.MaxDescriptionRunes, Unit: "characters"},
		"sku":               {Max: listing.MaxSKULength, Unit: "characters"},
		"price":             {Max: listing.MaxPrice, Unit: "VND"},
		"brand_other":       {Max: listing.MaxBrandOtherRunes, Unit: "characters"},
		"weight":            {Max: listing.MaxWeightGrams, Unit: "grams"},
		"bundle_title":      {Max: listing.MaxBundleTitleRunes, Unit: "characters"},
		"bundle_listings":   {Min: listing.MinBundleListings, Max: listing.MaxBundleListings, Unit: "items"},
		"image_size":        {Max: objects.MaxImageBytes, Unit: "bytes"},
		"moderation_note":   {Max: maxModerationNoteChars, Unit: "characters"},
	})
}
