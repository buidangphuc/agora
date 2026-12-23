package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// pending is a claimed row.
type pending struct {
	eventID, aggregateType, aggregateID, eventType string
	topic, requestID, traceparent                  string
	payload                                        []byte
	attempts                                       int
	seq                                            int64
}

// claimCols is the column list scanned into a pending row.
const claimCols = `event_id, aggregate_type, aggregate_id, event_type, payload, COALESCE(topic, ''), request_id, COALESCE(traceparent, ''), attempts, seq`

func scanPending(row pgx.Row) (pending, error) {
	var p pending
	err := row.Scan(&p.eventID, &p.aggregateType, &p.aggregateID, &p.eventType, &p.payload, &p.topic, &p.requestID, &p.traceparent, &p.attempts, &p.seq)
	return p, err
}

// claimableCond is true for a row a relayer may take now: pending, due and not
// leased by another relayer.
const claimableCond = `status = 'pending' AND available_at <= now() AND (locked_until IS NULL OR locked_until <= now())`

// claim leases up to batch rows for lock and returns them grouped by
// aggregate, each group in seq order, with the aggregate the next scan should
// start after (nil to start from the beginning).
//
// Order is per aggregate: only an aggregate's head (its oldest unpublished row)
// may be claimed, and only when the head is pending, due and unleased. An
// aggregate whose head is parked, backing off or leased by another relayer is
// blocked, and its backlog is never looked at. A claimed head brings along its
// run: the rows right behind it that are claimable too, so one pass moves a
// long backlog of one aggregate by up to batch rows instead of one.
//
// The heads are found with a recursive skip scan over the partial index
// (aggregate_type, aggregate_id, seq) WHERE status <> 'published': one index
// probe per aggregate, never one per row, so work grows with the number of
// aggregates that have unpublished rows, not with their backlog. Heads are
// visited in aggregate key order starting after the cursor, then wrapping to the
// start; the scan is lazy and stops once batch claimable heads were found, so a
// busy low key cannot starve a high one. Heads are locked with FOR UPDATE SKIP
// LOCKED, so concurrent relayers never share an aggregate: a relayer that does
// not get the head does not touch the run.
func (s *Store) claim(ctx context.Context, batch int, lock time.Duration, after *aggKey) (_ []pending, next *aggKey, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("claim outbox rows: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	lockSecs := lock.Seconds()

	ids, next, err := s.findHeads(ctx, tx, batch, after)
	if err != nil {
		return nil, nil, err
	}
	if len(ids) == 0 {
		return nil, next, tx.Commit(ctx)
	}

	headRows, err := tx.Query(ctx, `
		UPDATE `+s.table+` SET locked_until = now() + ($2::float8 * interval '1 second')
		WHERE event_id IN (
			SELECT event_id FROM `+s.table+` WHERE event_id = ANY($1) AND `+claimableCond+`
			FOR UPDATE SKIP LOCKED)
		RETURNING `+claimCols, ids, lockSecs)
	if err != nil {
		return nil, nil, fmt.Errorf("lock outbox heads: %w", err)
	}
	var heads []pending
	for headRows.Next() {
		p, err := scanPending(headRows)
		if err != nil {
			headRows.Close()
			return nil, nil, fmt.Errorf("scan outbox row: %w", err)
		}
		heads = append(heads, p)
	}
	headRows.Close()
	if err := headRows.Err(); err != nil {
		return nil, nil, fmt.Errorf("lock outbox heads: %w", err)
	}

	out := heads
	if perHead := (batch+len(heads)-1)/max(len(heads), 1) - 1; perHead > 0 && len(heads) > 0 {
		runs, err := s.runs(ctx, tx, heads, perHead, lockSecs)
		if err != nil {
			return nil, nil, err
		}
		out = out[:0:0]
		for i, h := range heads {
			out = append(out, h)
			out = append(out, runs[i]...)
		}
		if len(out) > batch {
			extra := out[batch:]
			out = out[:batch]
			if err := s.unlock(ctx, tx, extra); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("claim outbox rows: %w", err)
	}
	return out, next, nil
}

// findHeads returns the event ids of up to batch claimable heads, scanning
// after the cursor first and wrapping to the start, and the aggregate of the
// last head found (nil when there is none, so the next scan starts over).
func (s *Store) findHeads(ctx context.Context, tx pgx.Tx, batch int, after *aggKey) (ids []string, last *aggKey, err error) {
	scan := func(mode headMode, limit int, args ...any) error {
		rows, err := tx.Query(ctx, headsSQL(s.table, mode), append([]any{limit}, args...)...)
		if err != nil {
			return fmt.Errorf("find outbox heads: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var k aggKey
			if err := rows.Scan(&id, &k.typ, &k.id); err != nil {
				return fmt.Errorf("scan outbox head: %w", err)
			}
			ids, last = append(ids, id), &k
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("find outbox heads: %w", err)
		}
		return nil
	}
	if after == nil {
		return ids, last, scan(scanAll, batch)
	}
	if err := scan(scanAfter, batch, after.typ, after.id); err != nil {
		return nil, nil, err
	}
	if len(ids) < batch {
		if err := scan(scanThrough, batch-len(ids), after.typ, after.id); err != nil {
			return nil, nil, err
		}
	}
	return ids, last, nil
}

// headMode bounds the head scan by the cursor.
type headMode int

const (
	scanAll     headMode = iota // every aggregate
	scanAfter                   // aggregates after the cursor ($2, $3)
	scanThrough                 // aggregates up to and including the cursor ($2, $3)
)

// headsSQL is the skip scan that finds up to $1 claimable aggregate heads, as
// (event_id, aggregate_type, aggregate_id). It is a function of the table so a
// test can EXPLAIN exactly what claim runs.
//
// The scan after a cursor starts at an index boundary. The scan up to a cursor
// (the wrap-around) must not use an upper bound in the index probe: a row
// comparison bounds only the leading column, so the probe past the last wanted
// aggregate would read the whole tail of the index, backlog included. It stops
// instead from the outside, by not stepping from a head at or past the cursor,
// and drops the one head it read beyond it.
func headsSQL(table string, mode headMode) string {
	const key = `(aggregate_type, aggregate_id)`
	var seedBound, stepFilter, endWhere string
	switch mode {
	case scanAfter:
		seedBound = ` AND ` + key + ` > ($2, $3)`
	case scanThrough:
		stepFilter = ` WHERE (h.aggregate_type, h.aggregate_id) < ($2, $3)`
		endWhere = ` AND ` + key + ` <= ($2, $3)`
	}
	headSQL := `SELECT event_id, aggregate_type, aggregate_id, seq, status, available_at, locked_until FROM ` + table + `
		WHERE status <> 'published'`
	return `
		WITH RECURSIVE heads AS (
			(` + headSQL + seedBound + ` ORDER BY aggregate_type, aggregate_id, seq LIMIT 1)
			UNION ALL
			SELECT n.* FROM heads h CROSS JOIN LATERAL (
				` + headSQL + ` AND ` + key + ` > (h.aggregate_type, h.aggregate_id)
				ORDER BY aggregate_type, aggregate_id, seq LIMIT 1) n` + stepFilter + `
		)
		SELECT event_id, aggregate_type, aggregate_id FROM heads WHERE ` + claimableCond + endWhere + ` LIMIT $1`
}

// runs finds, per head, up to limit rows right behind it that are claimable,
// leases them and returns them per head (same index as heads). A run stops at
// the first row that is not claimable, so order is never skipped.
func (s *Store) runs(ctx context.Context, tx pgx.Tx, heads []pending, limit int, lockSecs float64) ([][]pending, error) {
	types, aggs, seqs := make([]string, len(heads)), make([]string, len(heads)), make([]int64, len(heads))
	for i, h := range heads {
		types[i], aggs[i], seqs[i] = h.aggregateType, h.aggregateID, h.seq
	}
	rows, err := tx.Query(ctx, `
		SELECT h.ord, f.ok, f.event_id, f.aggregate_type, f.aggregate_id, f.event_type, f.payload, f.topic, f.request_id, f.traceparent, f.attempts, f.seq
		FROM unnest($1::text[], $2::text[], $3::bigint[]) WITH ORDINALITY AS h(t, a, seq, ord)
		CROSS JOIN LATERAL (
			SELECT (`+claimableCond+`) AS ok, event_id, aggregate_type, aggregate_id, event_type, payload,
			       COALESCE(topic, '') AS topic, request_id, COALESCE(traceparent, '') AS traceparent, attempts, seq
			FROM `+s.table+`
			WHERE aggregate_type = h.t AND aggregate_id = h.a AND status <> 'published' AND seq > h.seq
			ORDER BY seq LIMIT $4) f
		ORDER BY h.ord, f.seq`, types, aggs, seqs, limit)
	if err != nil {
		return nil, fmt.Errorf("find outbox runs: %w", err)
	}
	runs := make([][]pending, len(heads))
	stopped := make([]bool, len(heads))
	for rows.Next() {
		var (
			ord int
			ok  bool
			p   pending
		)
		if err := rows.Scan(&ord, &ok, &p.eventID, &p.aggregateType, &p.aggregateID, &p.eventType, &p.payload, &p.topic, &p.requestID, &p.traceparent, &p.attempts, &p.seq); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan outbox run: %w", err)
		}
		i := ord - 1
		if stopped[i] || !ok {
			stopped[i] = true
			continue
		}
		runs[i] = append(runs[i], p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("find outbox runs: %w", err)
	}

	var all []string
	for _, r := range runs {
		for _, p := range r {
			all = append(all, p.eventID)
		}
	}
	if len(all) == 0 {
		return runs, nil
	}
	locked, err := tx.Query(ctx, `
		UPDATE `+s.table+` SET locked_until = now() + ($2::float8 * interval '1 second')
		WHERE event_id = ANY($1) AND `+claimableCond+` RETURNING event_id`, all, lockSecs)
	if err != nil {
		return nil, fmt.Errorf("lock outbox runs: %w", err)
	}
	got := map[string]bool{}
	for locked.Next() {
		var id string
		if err := locked.Scan(&id); err != nil {
			locked.Close()
			return nil, fmt.Errorf("scan locked outbox row: %w", err)
		}
		got[id] = true
	}
	locked.Close()
	if err := locked.Err(); err != nil {
		return nil, fmt.Errorf("lock outbox runs: %w", err)
	}
	// A row that could not be leased ends its run; leased rows behind it go back.
	for i, r := range runs {
		j := 0
		for j < len(r) && got[r[j].eventID] {
			delete(got, r[j].eventID)
			j++
		}
		runs[i] = r[:j]
	}
	var cut []string
	for id := range got {
		cut = append(cut, id)
	}
	if err := s.unlockIDs(ctx, tx, cut); err != nil {
		return nil, err
	}
	return runs, nil
}

func (s *Store) unlock(ctx context.Context, tx pgx.Tx, rows []pending) error {
	ids := make([]string, len(rows))
	for i, p := range rows {
		ids[i] = p.eventID
	}
	return s.unlockIDs(ctx, tx, ids)
}

func (s *Store) unlockIDs(ctx context.Context, tx pgx.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE `+s.table+` SET locked_until = NULL WHERE event_id = ANY($1) AND status = 'pending'`, ids); err != nil {
		return fmt.Errorf("unlock outbox rows: %w", err)
	}
	return nil
}
