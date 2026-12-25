package order

import (
	"sort"
	"time"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type quoteGroupInput struct {
	sellerID        string
	itemIDs         []string
	itemsSubtotal   int64
	shopVoucherCode string
	shopDiscount    int64
}

type quoteInput struct {
	province         identityv1.Province
	platformDiscount int64
	groups           []quoteGroupInput
}

type quoteGroup struct {
	sellerID            string
	itemIDs             []string
	itemsSubtotal       int64
	shippingFee         int64
	isFreeShipping      bool
	shopVoucherCode     string
	shopDiscount        int64
	platformDiscount    int64
	totalAmount         int64
	estimatedDeliveryAt time.Time
}

type quoteResult struct {
	groups        []quoteGroup
	itemsSubtotal int64
	shippingFee   int64
	totalAmount   int64
}

func (s *OrderService) quoteCheckout(in quoteInput) quoteResult {
	inputs := append([]quoteGroupInput(nil), in.groups...)
	sort.SliceStable(inputs, func(i, j int) bool { return inputs[i].sellerID < inputs[j].sellerID })

	var itemsTotal int64
	for _, g := range inputs {
		itemsTotal += g.itemsSubtotal
	}

	shares := make([]int64, len(inputs))
	var allocated int64
	if itemsTotal > 0 {
		for i, g := range inputs {
			shares[i] = proRata(in.platformDiscount, g.itemsSubtotal, itemsTotal)
			allocated += shares[i]
		}
	}
	remainder := in.platformDiscount - allocated
	if remainder > 0 && len(inputs) > 0 {
		bySize := make([]int, len(inputs))
		for i := range bySize {
			bySize[i] = i
		}
		sort.SliceStable(bySize, func(a, b int) bool {
			return inputs[bySize[a]].itemsSubtotal > inputs[bySize[b]].itemsSubtotal
		})
		for _, i := range bySize {
			add := min(remainder, max(0, inputs[i].itemsSubtotal-shares[i]))
			shares[i] += add
			remainder -= add
		}
		shares[bySize[0]] += remainder
	}

	res := quoteResult{groups: make([]quoteGroup, 0, len(inputs))}
	for i, g := range inputs {
		fee, free, _, _, eta := s.CalculateShippingFee(in.province, g.itemsSubtotal)
		total := g.itemsSubtotal + fee - g.shopDiscount - shares[i]
		if total < 0 {
			total = 0
		}
		res.groups = append(res.groups, quoteGroup{
			sellerID:            g.sellerID,
			itemIDs:             g.itemIDs,
			itemsSubtotal:       g.itemsSubtotal,
			shippingFee:         fee,
			isFreeShipping:      free,
			shopVoucherCode:     g.shopVoucherCode,
			shopDiscount:        g.shopDiscount,
			platformDiscount:    shares[i],
			totalAmount:         total,
			estimatedDeliveryAt: eta,
		})
		res.itemsSubtotal += g.itemsSubtotal
		res.shippingFee += fee
		res.totalAmount += total
	}
	return res
}
