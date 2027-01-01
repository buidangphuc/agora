package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type ReturnedUnits struct {
	ReservationID string
	Quantity      int32
}

type soldUnits struct {
	ID        string
	ListingID string
	VariantID string
	Quantity  int32
	Status    string
}

type keyedUnits struct {
	ID       string
	Quantity int32
}

func (r *PostgresListingRepository) ReturnStock(ctx context.Context, key string, items []ReturnedUnits) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin return tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('reservation_returns'), hashtext($1))`, key); err != nil {
		return fmt.Errorf("lock return key: %w", err)
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ReservationID
	}
	sold, err := lockSoldUnits(ctx, tx, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, ok := sold[id]; !ok {
			return fmt.Errorf("reservation %q: %w", id, ErrReservationNotFound)
		}
	}
	rows, err := tx.Query(ctx, `SELECT reservation_id, quantity FROM reservation_returns WHERE return_key = $1`, key)
	if err != nil {
		return fmt.Errorf("read return key: %w", err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[keyedUnits])
	if err != nil {
		return fmt.Errorf("read return key: %w", err)
	}
	if len(stored) > 0 {
		if !sameUnits(stored, items) {
			return fmt.Errorf("reservation %q: %w", ids[0], ErrReturnKeyTaken)
		}
		return tx.Commit(ctx)
	}
	for _, id := range ids {
		if sold[id].Status != ReservationCommitted {
			return fmt.Errorf("reservation %q: %w", id, ErrReservationNotCommitted)
		}
	}
	returned, err := returnedUnits(ctx, tx, ids)
	if err != nil {
		return err
	}
	for _, it := range items {
		if int64(returned[it.ReservationID])+int64(it.Quantity) > int64(sold[it.ReservationID].Quantity) {
			return fmt.Errorf("reservation %q: %w", it.ReservationID, ErrReturnAboveReservation)
		}
	}
	listingIDs := make([]string, 0, len(items))
	for _, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO reservation_returns (reservation_id, return_key, quantity) VALUES ($1, $2, $3)`,
			it.ReservationID, key, it.Quantity); err != nil {
			return fmt.Errorf("record return of %q: %w", it.ReservationID, err)
		}
		listingIDs = append(listingIDs, sold[it.ReservationID].ListingID)
	}
	if err := lockListings(ctx, tx, listingIDs...); err != nil {
		return err
	}
	changes := stockChanges{}
	for _, it := range items {
		s := sold[it.ReservationID]
		if err := incrementStock(ctx, tx, s.ListingID, s.VariantID, it.Quantity); err != nil {
			if errors.Is(err, ErrNotFound) || errors.Is(err, ErrVariantNotFound) {
				continue
			}
			return err
		}
		changes.add(s.ListingID, s.VariantID)
	}
	if err := r.emitStockChanges(ctx, tx, changes); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit return tx: %w", err)
	}
	return nil
}

func lockSoldUnits(ctx context.Context, tx pgx.Tx, ids []string) (map[string]soldUnits, error) {
	rows, err := tx.Query(ctx, `SELECT reservation_id, listing_id, variant_id, quantity, status FROM reservations
		WHERE reservation_id = ANY($1) ORDER BY reservation_id FOR UPDATE`, ids)
	if err != nil {
		return nil, fmt.Errorf("lock reservations: %w", err)
	}
	locked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[soldUnits])
	if err != nil {
		return nil, fmt.Errorf("lock reservations: %w", err)
	}
	out := make(map[string]soldUnits, len(locked))
	for _, s := range locked {
		out[s.ID] = s
	}
	return out, nil
}

func returnedUnits(ctx context.Context, tx pgx.Tx, ids []string) (map[string]int32, error) {
	rows, err := tx.Query(ctx, `SELECT reservation_id, sum(quantity)::int FROM reservation_returns
		WHERE reservation_id = ANY($1) GROUP BY reservation_id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read returned units: %w", err)
	}
	sums, err := pgx.CollectRows(rows, pgx.RowToStructByPos[keyedUnits])
	if err != nil {
		return nil, fmt.Errorf("read returned units: %w", err)
	}
	out := make(map[string]int32, len(sums))
	for _, s := range sums {
		out[s.ID] = s.Quantity
	}
	return out, nil
}

func sameUnits(stored []keyedUnits, items []ReturnedUnits) bool {
	if len(stored) != len(items) {
		return false
	}
	quantities := make(map[string]int32, len(stored))
	for _, s := range stored {
		quantities[s.ID] = s.Quantity
	}
	for _, it := range items {
		if quantities[it.ReservationID] != it.Quantity {
			return false
		}
	}
	return true
}
