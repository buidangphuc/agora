package order

import (
	"sort"
	"time"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type quoteGroupInput struct {
	sellerID        string
	shipFrom        identityv1.Province
	itemIDs         []string
	itemsSubtotal   int64
	shopVoucherCode string
	shopDiscount    int64
}

type quoteInput struct {
	province         identityv1.Province
	platformDiscount int64
	withoutShipping  bool
	xuAmount         int64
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
	xuAmount            int64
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
		fee, free, _, _, eta := s.CalculateShippingFee(g.shipFrom, in.province, g.itemsSubtotal)
		if in.withoutShipping {
			fee, free = 0, false
		}
		share := capShare(shares[i], g.itemsSubtotal+fee-g.shopDiscount)
		total := max(0, g.itemsSubtotal+fee-g.shopDiscount-share)
		res.groups = append(res.groups, quoteGroup{
			sellerID:            g.sellerID,
			itemIDs:             g.itemIDs,
			itemsSubtotal:       g.itemsSubtotal,
			shippingFee:         fee,
			isFreeShipping:      free,
			shopVoucherCode:     g.shopVoucherCode,
			shopDiscount:        g.shopDiscount,
			platformDiscount:    share,
			totalAmount:         total,
			estimatedDeliveryAt: eta,
		})
		res.itemsSubtotal += g.itemsSubtotal
		res.shippingFee += fee
		res.totalAmount += total
	}
	res.applyXu(in.xuAmount)
	return res
}

func capShare(share, payable int64) int64 {
	return max(0, min(share, payable))
}

func (q *quoteResult) applyXu(amount int64) {
	if amount <= 0 {
		return
	}
	payable := make([]int64, len(q.groups))
	for i, g := range q.groups {
		payable[i] = g.totalAmount
	}
	for i, share := range splitXu(min(amount, q.totalAmount), payable) {
		q.groups[i].xuAmount = share
		q.groups[i].totalAmount -= share
		q.totalAmount -= share
	}
}
