package events

import (
	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func VariantOptionsWire(options []store.VariantOption) []*listingv1.VariantOption {
	out := make([]*listingv1.VariantOption, 0, len(options))
	for _, o := range options {
		w := &listingv1.VariantOption{Group: variantoptions.GroupEnum(o.Group)}
		if o.Value != "" {
			w.Choice = &listingv1.VariantOption_Value{Value: o.Value}
		} else {
			w.Choice = &listingv1.VariantOption_CustomText{CustomText: o.CustomText}
		}
		out = append(out, w)
	}
	return out
}
