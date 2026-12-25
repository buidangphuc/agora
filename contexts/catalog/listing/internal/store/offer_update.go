package store

type PriceChange struct {
	Price    int64
	Expected int64
}

type StockChange struct {
	Delta    int32
	Expected int32
}

// OfferItem changes the listing itself, or one variant when VariantID is set.
// Invalid marks an update that the caller already refused.
type OfferItem struct {
	VariantID string
	Price     *PriceChange
	Stock     *StockChange
	Invalid   bool
}

type OfferStatus string

const (
	OfferOK             OfferStatus = "ok"
	OfferConflict       OfferStatus = "conflict"
	OfferStockBelowZero OfferStatus = "stock_below_zero"
	OfferLocked         OfferStatus = "locked"
	OfferNotFound       OfferStatus = "not_found"
	OfferInvalid        OfferStatus = "invalid"
	OfferNotApplied     OfferStatus = "not_applied"
)

// OfferResult carries the stored price and stock.
type OfferResult struct {
	VariantID string      `json:"variant_id"`
	Status    OfferStatus `json:"status"`
	Price     int64       `json:"price"`
	Stock     int32       `json:"stock"`
}
