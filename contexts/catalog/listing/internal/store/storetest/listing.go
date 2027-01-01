package storetest

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
)

type InMemoryListingRepository struct {
	mu           sync.RWMutex
	byID         map[string]store.Listing
	reservations map[string]memReservation
	returns      map[string]map[string]int32
	stockEvent   store.StockEventBuilder
	stockRows    []store.OutboxRow
}
type memReservation struct {
	listingID string
	variantID string
	quantity  int32
	expiresAt time.Time
	status    string
}

func NewInMemoryListingRepository(seed ...store.Listing) *InMemoryListingRepository {
	if len(seed) == 0 {
		seed = []store.Listing{{
			ID:          "seed-1",
			Title:       "Seed listing",
			Description: "In-memory row proving the read path end-to-end.",
			Price:       1_500_000_000,
			Currency:    "VND",
			Status:      store.StatusPublished,
			Stock:       100,
		}}
	}
	byID := make(map[string]store.Listing, len(seed))
	for _, l := range seed {
		byID[l.ID] = l
	}
	return &InMemoryListingRepository{byID: byID, reservations: map[string]memReservation{}, returns: map[string]map[string]int32{}}
}

func (r *InMemoryListingRepository) Get(_ context.Context, id string) (store.Listing, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	l, ok := r.byID[id]
	if !ok {
		return store.Listing{}, store.ErrNotFound
	}
	return l, nil
}

func (r *InMemoryListingRepository) List(_ context.Context, cursor string, pageSize int32, status store.ListingStatus) (store.Page, error) {
	var at time.Time
	var afterID string
	if cursor != "" {
		var err error
		if at, afterID, err = store.ParseTimeCursor(cursor); err != nil {
			return store.Page{}, err
		}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	matching := make([]store.Listing, 0, len(r.byID))
	for _, l := range r.byID {
		if status == "" || l.Status == status {
			matching = append(matching, l)
		}
	}
	newestFirst := func(a, b store.Listing) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(b.ID, a.ID))
	}
	slices.SortFunc(matching, newestFirst)

	limit := pagination.Clamp(int(pageSize), store.DefaultPageSize, store.MaxPageSize)
	items := make([]store.Listing, 0, limit)
	var next string
	for _, l := range matching {
		if cursor != "" && newestFirst(l, store.Listing{ID: afterID, CreatedAt: at}) <= 0 {
			continue
		}
		if len(items) == limit {
			last := items[len(items)-1]
			next = store.EncodeTimeCursor(last.CreatedAt, last.ID)
			break
		}
		items = append(items, l)
	}
	return store.Page{Items: items, NextCursor: next, Total: int64(len(matching))}, nil
}

func (r *InMemoryListingRepository) ListByOwner(_ context.Context, ownerID string, filter store.ListingFilter, cursor string, pageSize int32) (store.Page, error) {
	if cursor != "" {
		r.mu.RLock()
		at, ok := r.byID[cursor]
		r.mu.RUnlock()
		if !ok || at.SellerID != ownerID {
			return store.Page{}, store.ErrInvalidCursor
		}
	}
	q := strings.ToLower(filter.Query)
	return r.page(cursor, pageSize, func(l store.Listing) bool {
		if l.SellerID != ownerID {
			return false
		}
		if len(filter.Statuses) > 0 && !slices.Contains(filter.Statuses, l.Status) {
			return false
		}
		return q == "" || strings.Contains(strings.ToLower(l.Title), q)
	}), nil
}

func (r *InMemoryListingRepository) page(cursor string, pageSize int32, keep func(store.Listing) bool) store.Page {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]string, 0, len(r.byID))
	var total int64
	for id, l := range r.byID {
		if keep(l) {
			ids = append(ids, id)
			total++
		}
	}
	sort.Strings(ids)

	limit := pagination.Clamp(int(pageSize), store.DefaultPageSize, store.MaxPageSize)
	items := make([]store.Listing, 0, limit)
	var next string
	for _, id := range ids {
		if cursor != "" && id <= cursor {
			continue
		}
		if len(items) == limit {
			next = items[len(items)-1].ID
			break
		}
		items = append(items, r.byID[id])
	}
	return store.Page{Items: items, NextCursor: next, Total: total}
}

func (r *InMemoryListingRepository) Create(_ context.Context, l store.Listing) (store.Listing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.insertLocked(l), nil
}

func (r *InMemoryListingRepository) insertLocked(l store.Listing) store.Listing {
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	}
	r.byID[l.ID] = l
	return l
}

func (r *InMemoryListingRepository) Update(_ context.Context, l store.Listing) (store.Listing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[l.ID]
	if !ok {
		return store.Listing{}, store.ErrNotFound
	}
	next, err := r.applyUpdateLocked(cur, l)
	if err != nil {
		return store.Listing{}, err
	}
	r.byID[l.ID] = next
	return next, nil
}

func (r *InMemoryListingRepository) applyUpdateLocked(cur, l store.Listing) (store.Listing, error) {
	stored := map[string]store.Variant{}
	for _, v := range cur.Variants {
		stored[v.ID] = v
	}
	kept := map[string]bool{}
	for _, v := range l.Variants {
		if v.ID == "" {
			continue
		}
		if _, ok := stored[v.ID]; !ok || kept[v.ID] {
			return store.Listing{}, store.ErrVariantInvalid
		}
		kept[v.ID] = true
	}
	deltas := map[string]int32{}
	for _, d := range l.VariantStockDeltas {
		if _, dup := deltas[d.VariantID]; dup || !kept[d.VariantID] {
			return store.Listing{}, store.ErrVariantInvalid
		}
		deltas[d.VariantID] = d.Delta
	}
	removed := map[string]bool{}
	for id := range stored {
		if !kept[id] {
			removed[id] = true
		}
	}
	for _, res := range r.reservations {
		if res.listingID == l.ID && res.status == store.ReservationActive && removed[res.variantID] {
			return store.Listing{}, store.ErrVariantReserved
		}
	}

	next := l
	next.StockDelta, next.VariantStockDeltas = 0, nil
	next.CreatedAt = cur.CreatedAt
	stock, err := addStock(cur.Stock, l.StockDelta, r.outstandingLocked(l.ID, ""))
	if err != nil {
		return store.Listing{}, err
	}
	next.Stock = stock

	incoming := map[string]store.Variant{}
	for _, v := range l.Variants {
		if v.ID != "" {
			incoming[v.ID] = v
		}
	}
	next.Variants = nil
	for _, old := range cur.Variants {
		in, ok := incoming[old.ID]
		if !ok {
			continue
		}
		v := store.Variant{ID: old.ID, ListingID: l.ID, Name: in.Name, SKU: in.SKU, Price: in.Price, ImageURL: in.ImageURL, Options: in.Options, Stock: old.Stock}
		if v.Stock, err = addStock(old.Stock, deltas[old.ID], r.outstandingLocked(l.ID, old.ID)); err != nil {
			return store.Listing{}, err
		}
		next.Variants = append(next.Variants, v)
	}
	for _, v := range l.Variants {
		if v.ID == "" {
			v.ID = uuid.NewString()
			v.ListingID = l.ID
			next.Variants = append(next.Variants, v)
		}
	}
	return next, nil
}

func (r *InMemoryListingRepository) outstandingLocked(listingID, variantID string) int64 {
	var sum int64
	for id, res := range r.reservations {
		if res.listingID == listingID && res.variantID == variantID && res.status != store.ReservationReleased {
			sum += int64(res.quantity - r.returnedLocked(id))
		}
	}
	return sum
}

func addStock(current, delta int32, outstanding int64) (int32, error) {
	sum := int64(current) + int64(delta)
	switch {
	case sum < 0:
		return 0, store.ErrStockBelowZero
	case sum > 2147483647-outstanding:
		return 0, store.ErrStockOverflow
	}
	return int32(sum), nil
}

func (r *InMemoryListingRepository) Delete(_ context.Context, id string) (store.Listing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.byID[id]
	if !ok {
		return store.Listing{}, store.ErrNotFound
	}
	delete(r.byID, id)
	return l, nil
}

func (r *InMemoryListingRepository) reserveLocked(listingID, variantID string, quantity int32) error {
	l, ok := r.byID[listingID]
	if !ok && variantID != "" {
		return store.ErrVariantNotFound
	}
	if !ok {
		return store.ErrNotFound
	}
	if variantID == "" {
		if l.Stock < quantity {
			return store.ErrOutOfStock
		}
		l.Stock -= quantity
		r.byID[listingID] = l
		return nil
	}
	for i := range l.Variants {
		if l.Variants[i].ID == variantID {
			if l.Variants[i].Stock < quantity {
				return store.ErrOutOfStock
			}
			l.Variants[i].Stock -= quantity
			r.byID[listingID] = l
			return nil
		}
	}
	return store.ErrVariantNotFound
}

func (r *InMemoryListingRepository) releaseLocked(listingID, variantID string, quantity int32) error {
	l, ok := r.byID[listingID]
	if !ok {
		return store.ErrNotFound
	}
	if variantID == "" {
		l.Stock += quantity
		r.byID[listingID] = l
		return nil
	}
	for i := range l.Variants {
		if l.Variants[i].ID == variantID {
			l.Variants[i].Stock += quantity
			r.byID[listingID] = l
			return nil
		}
	}
	return store.ErrVariantNotFound
}

func (r *InMemoryListingRepository) ReserveStockIdempotent(ctx context.Context, reservationID, listingID, variantID string, quantity int32, expiresAt time.Time) error {
	if reservationID == "" {
		return store.ErrReservationIDRequired
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if res, ok := r.reservations[reservationID]; ok {
		if res.status == store.ReservationReleased {
			return store.ErrReservationReleased
		}
		if res.listingID != listingID || res.variantID != variantID || res.quantity != quantity {
			return store.ErrReservationMismatch
		}
		return nil
	}
	if l, ok := r.byID[listingID]; ok && l.Status != store.StatusPublished {
		return store.ErrListingNotReservable
	}
	return r.txLocked(ctx, func(changes stockChanges) error {
		if err := r.reserveLocked(listingID, variantID, quantity); err != nil {
			return err
		}
		r.reservations[reservationID] = memReservation{
			listingID: listingID,
			variantID: variantID,
			quantity:  quantity,
			expiresAt: expiresAt,
			status:    store.ReservationActive,
		}
		changes.add(listingID, variantID)
		return nil
	})
}

func (r *InMemoryListingRepository) SweepExpiredReservations(ctx context.Context, now time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	released := 0
	err := r.txLocked(ctx, func(changes stockChanges) error {
		for id, res := range r.reservations {
			if res.status != store.ReservationActive || res.expiresAt.After(now) {
				continue
			}
			if err := r.releaseLocked(res.listingID, res.variantID, res.quantity); err == nil {
				changes.add(res.listingID, res.variantID)
			}
			res.status = store.ReservationReleased
			r.reservations[id] = res
			released++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return released, nil
}

func (r *InMemoryListingRepository) ReleaseReservation(ctx context.Context, reservationID string) (store.ReleaseOutcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return store.ReleaseUnknown, nil
	}
	if res.status == store.ReservationReleased {
		return store.ReleaseNoOp, nil
	}
	rest := res.quantity - r.returnedLocked(reservationID)
	err := r.txLocked(ctx, func(changes stockChanges) error {
		if rest > 0 {
			if err := r.releaseLocked(res.listingID, res.variantID, rest); err == nil {
				changes.add(res.listingID, res.variantID)
			}
		}
		res.status = store.ReservationReleased
		r.reservations[reservationID] = res
		return nil
	})
	if err != nil {
		return store.ReleaseNoOp, err
	}
	return store.ReleaseApplied, nil
}

func (r *InMemoryListingRepository) ReturnStock(ctx context.Context, key string, items []store.ReturnedUnits) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, it := range items {
		if _, ok := r.reservations[it.ReservationID]; !ok {
			return store.ErrReservationNotFound
		}
	}
	units := make(map[string]int32, len(items))
	for _, it := range items {
		units[it.ReservationID] = it.Quantity
	}
	if stored, ok := r.returns[key]; ok {
		if !maps.Equal(stored, units) {
			return store.ErrReturnKeyTaken
		}
		return nil
	}
	for _, it := range items {
		if r.reservations[it.ReservationID].status != store.ReservationCommitted {
			return store.ErrReservationNotCommitted
		}
	}
	for _, it := range items {
		if int64(r.returnedLocked(it.ReservationID))+int64(it.Quantity) > int64(r.reservations[it.ReservationID].quantity) {
			return store.ErrReturnAboveReservation
		}
	}
	return r.txLocked(ctx, func(changes stockChanges) error {
		r.returns[key] = units
		for _, it := range items {
			res := r.reservations[it.ReservationID]
			if err := r.releaseLocked(res.listingID, res.variantID, it.Quantity); err == nil {
				changes.add(res.listingID, res.variantID)
			}
		}
		return nil
	})
}

func (r *InMemoryListingRepository) returnedLocked(reservationID string) int32 {
	var sum int32
	for _, units := range r.returns {
		sum += units[reservationID]
	}
	return sum
}

func (r *InMemoryListingRepository) CommitReservation(_ context.Context, reservationID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return store.ErrReservationNotFound
	}
	switch res.status {
	case store.ReservationActive:
		res.status = store.ReservationCommitted
		r.reservations[reservationID] = res
		return nil
	case store.ReservationCommitted:
		return nil
	default:
		return store.ErrReservationReleased
	}
}

var _ store.ListingRepository = (*InMemoryListingRepository)(nil)

func (r *InMemoryListingRepository) WithStockEvents(b store.StockEventBuilder) *InMemoryListingRepository {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stockEvent = b
	return r
}

func (r *InMemoryListingRepository) StockEventRows() []store.OutboxRow {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]store.OutboxRow(nil), r.stockRows...)
}

func (r *InMemoryListingRepository) txLocked(ctx context.Context, mutate func(changes stockChanges) error) error {
	savedListings := make(map[string]store.Listing, len(r.byID))
	for id, l := range r.byID {
		l.Variants = append([]store.Variant(nil), l.Variants...)
		savedListings[id] = l
	}
	savedRes := make(map[string]memReservation, len(r.reservations))
	for id, v := range r.reservations {
		savedRes[id] = v
	}
	savedReturns := maps.Clone(r.returns)
	rollback := func() { r.byID, r.reservations, r.returns = savedListings, savedRes, savedReturns }

	changes := stockChanges{}
	if err := mutate(changes); err != nil {
		rollback()
		return err
	}
	if r.stockEvent == nil {
		return nil
	}
	var rows []store.OutboxRow
	for _, listingID := range changes.listings() {
		l, ok := r.byID[listingID]
		if !ok {
			continue
		}
		snap := store.StockSnapshot{ListingID: listingID, Stock: l.Stock}
		changed := changes[listingID]
		for _, v := range l.Variants {
			if changed[v.ID] {
				snap.Variants = append(snap.Variants, v)
			}
		}
		row, err := r.stockEvent(ctx, snap)
		if err != nil {
			rollback()
			return err
		}
		rows = append(rows, row)
	}
	r.stockRows = append(r.stockRows, rows...)
	return nil
}

type stockChanges map[string]map[string]bool

func (c stockChanges) add(listingID, variantID string) {
	if c[listingID] == nil {
		c[listingID] = map[string]bool{}
	}
	if variantID != "" {
		c[listingID][variantID] = true
	}
}

func (c stockChanges) listings() []string {
	out := make([]string, 0, len(c))
	for id := range c {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (r *InMemoryListingRepository) countSellerLocked(sellerID string) int64 {
	var n int64
	for _, l := range r.byID {
		if l.SellerID == sellerID {
			n++
		}
	}
	return n
}

func (r *InMemoryListingRepository) CountBySeller(_ context.Context, sellerID string) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.countSellerLocked(sellerID), nil
}

func (r *InMemoryListingRepository) CreateCapped(_ context.Context, l store.Listing, limit int64) (store.Listing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit >= 0 && r.countSellerLocked(l.SellerID) >= limit {
		return store.Listing{}, store.ErrListingCapReached
	}
	return r.insertLocked(l), nil
}

// GetByIDs returns the known listings among ids; unknown ids are omitted.
func (r *InMemoryListingRepository) GetByIDs(_ context.Context, ids []string) (map[string]store.Listing, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]store.Listing, len(ids))
	for _, id := range ids {
		if l, ok := r.byID[id]; ok {
			out[id] = l
		}
	}
	return out, nil
}

func (r *InMemoryListingRepository) ReservationStates(_ context.Context, ids []string) ([]store.ReservationState, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.ReservationState
	for _, id := range slices.Sorted(slices.Values(ids)) {
		if res, ok := r.reservations[id]; ok {
			out = append(out, store.ReservationState{ID: id, Status: res.status, Quantity: res.quantity, Returned: r.returnedLocked(id)})
		}
	}
	return out, nil
}
