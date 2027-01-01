package duckdb

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

var insertEngagementFactsSQL = buildIdempotentInsert(warehouse.EngagementFactsTableName,
	[]string{"event_id", "fact", "user_id", "listing_id", "seller_id", "rating", "occurred_at", "ingested_at", "review_id"},
	[]string{"VARCHAR", "VARCHAR", "VARCHAR", "VARCHAR", "VARCHAR", "INTEGER", "TIMESTAMP", "TIMESTAMP", "VARCHAR"})

// WriteEngagementFacts appends the batch in one transaction, idempotent on event_id.
func (w *Writer) WriteEngagementFacts(ctx context.Context, batch []*warehouse.EngagementFactRecord) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, insertEngagementFactsSQL)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare insert engagement facts: %w", err)
	}
	defer stmt.Close()

	var users []string
	for _, r := range batch {
		users = append(users, r.UserID)
	}
	erased, err := w.tombstones(ctx, tx, distinct(users))
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	ingestedAt := w.now().UTC()
	for _, r := range batch {
		userID := r.UserID
		if pseudo, ok := erased[userID]; ok {
			userID = pseudo
		}
		var rating any // NULL unless the fact carries a rating
		if r.Fact == warehouse.FactReviewCreated {
			rating = int64(r.Rating)
		}
		var reviewID any // set on review facts only
		switch r.Fact {
		case warehouse.FactReviewCreated, warehouse.FactReviewHidden, warehouse.FactReviewUnhidden:
			reviewID = nullIfEmpty(r.ReviewID)
		}
		if _, err := stmt.ExecContext(ctx,
			r.EventID, string(r.Fact), userID, r.ListingID, r.SellerID, rating,
			r.OccurredAt.UTC(), ingestedAt, reviewID,
			r.EventID, // NOT EXISTS dedupe key
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert engagement fact %s: %w", r.EventID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit engagement facts batch: %w", err)
	}
	return nil
}

func buildInsertOrderFactsSQL() string {
	types := make([]string, len(warehouse.OrderFactsSchema))
	for i, c := range warehouse.OrderFactsSchema {
		types[i] = c.DuckDBType
	}
	return buildInsert(warehouse.OrderFactsTableName, warehouse.OrderFactsColumnNames(), types)
}

// WriteOrderFacts appends a batch of order line items in one transaction,
// idempotent on event_id.
func (w *Writer) WriteOrderFacts(ctx context.Context, batch []*warehouse.OrderFactRecord) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, insertOrderFactsSQL)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare insert order facts: %w", err)
	}
	defer stmt.Close()

	var buyers []string
	for _, r := range batch {
		buyers = append(buyers, r.BuyerID, r.SellerID)
	}
	erased, err := w.tombstones(ctx, tx, distinct(buyers))
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	fresh, err := newRows(ctx, tx, warehouse.OrderFactsTableName, batch, func(r *warehouse.OrderFactRecord) string { return r.EventID })
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	for _, r := range fresh {
		buyer := r.BuyerID
		if pseudo, ok := erased[buyer]; ok {
			buyer = pseudo
		}
		seller := r.SellerID
		if pseudo, ok := erased[seller]; ok {
			seller = pseudo
		}
		if _, err := stmt.ExecContext(ctx,
			r.EventID,
			r.OrderID,
			r.ListingID,
			r.VariantID,
			seller,
			int64(r.Quantity),
			r.UnitPrice,
			r.Currency,
			r.OccurredAt,
			string(r.Status),
			nullIfEmpty(buyer),
			r.LineAmount,
			r.RecordedAt,
			nullIfZero(r.OrderedAt),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert order fact row %s: %w", r.EventID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit order facts batch: %w", err)
	}
	return nil
}

// upsertListingSellerSQL refreshes a mapping only when the incoming event is not
// older than the stored one, so an out-of-order redelivery cannot regress it.
var upsertListingSellerSQL = fmt.Sprintf(
	`INSERT INTO %[1]s (listing_id, seller_id, updated_at, category_id, price, status) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (listing_id) DO UPDATE SET seller_id = excluded.seller_id, updated_at = excluded.updated_at,
  category_id = excluded.category_id, price = excluded.price, status = excluded.status
WHERE excluded.updated_at >= %[1]s.updated_at
  AND (%[1]s.status IS DISTINCT FROM '%[2]s' OR excluded.status = '%[2]s')`,
	warehouse.ListingSellersTableName, listingv1.ListingStatus_LISTING_STATUS_DELETED.String())

// UpsertListingSellers idempotently upserts listing -> seller mappings in one
// transaction (all-or-nothing, so the caller can commit offsets after nil).
func (w *Writer) UpsertListingSellers(ctx context.Context, batch []*warehouse.ListingSellerRecord) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, upsertListingSellerSQL)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare upsert listing_sellers: %w", err)
	}
	defer stmt.Close()
	sellers := make([]string, 0, len(batch))
	for _, r := range batch {
		sellers = append(sellers, r.SellerID)
	}
	erased, err := w.tombstones(ctx, tx, distinct(sellers))
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, r := range batch {
		seller := r.SellerID
		if pseudo, ok := erased[seller]; ok {
			seller = pseudo
		}
		var category any
		if r.CategoryID != "" {
			category = r.CategoryID
		}
		var price any
		if r.Price > 0 {
			price = r.Price
		}
		var status any
		if r.Status != "" {
			status = r.Status
		}
		if _, err := stmt.ExecContext(ctx, r.ListingID, seller, r.UpdatedAt.UTC(), category, price, status); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("upsert listing_sellers %s: %w", r.ListingID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit listing_sellers batch: %w", err)
	}
	return nil
}

func nullIfZero(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// nullIfEmpty maps "" to SQL NULL so "unattributed" has one representation.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
