package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

const OutboxTable = "outbox_events"

type MoveCommand struct {
	Code, RequestKey, ActorID, Note string
	To                              parcel.State
	Reason                          parcel.Reason
	ExpectedVersion                 int64
}

type Filter struct {
	States                 []parcel.State
	ToProvince             int32
	ShopID, Search         string
	CreatedFrom, CreatedTo *time.Time
	LateOnly, StuckOnly    bool
	Now, StuckBefore       time.Time
	Limit, Offset          int
}

type Stats struct {
	ByState                     map[parcel.State]int64
	Late, Stuck, DeliveredToday int64
}

const (
	columns = `code, direction, order_id, return_id, buyer_id, seller_id, shop_id, state, version, attempts,
		from_province, to_province, amount_to_collect, goods_value, currency, promised_at, last_moved_at, delivered_at, created_at`

	uniqueViolation = "23505"
)

var toBuyerOnly = " ON CONFLICT (order_id) WHERE direction = '" + string(parcel.ToBuyer) + "' DO NOTHING"

type Postgres struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	ob, err := outbox.NewStore(pool, OutboxTable)
	if err != nil {
		panic(fmt.Sprintf("store: outbox over %s: %v", OutboxTable, err))
	}
	return &Postgres{pool: pool, outbox: ob}
}

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func (p *Postgres) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, p.pool, fn)
}

func userHash(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return hex.EncodeToString(sum[:])
}

func lockUsers(ctx context.Context, tx pgx.Tx, userIDs ...string) error {
	slices.Sort(userIDs)
	for _, id := range slices.Compact(userIDs) {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "logistics-user:"+id); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
	}
	return nil
}

func unlessErased(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	hash := userHash(userID)
	var erased bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM erased_users WHERE user_hash = $1)`, hash).Scan(&erased); err != nil {
		return "", fmt.Errorf("look up erased user: %w", err)
	}
	if erased {
		return hash, nil
	}
	return userID, nil
}

func firstSight(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events (event_id, processed_at) VALUES ($1, $2) ON CONFLICT DO NOTHING`, eventID, now())
	if err != nil {
		return false, fmt.Errorf("remember event: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (p *Postgres) record(ctx context.Context, tx pgx.Tx, moved parcel.Parcel, e parcel.Event, requestKey string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO parcel_events (event_id, parcel_code, version, state, reason, note, actor_id, request_key, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		uuid.NewString(), moved.Code, e.Version, e.State, e.Reason, e.Note, e.ActorID, requestKey, e.OccurredAt); err != nil {
		return fmt.Errorf("store parcel event: %w", err)
	}
	row, err := events.Moved(moved, e.Reason)
	if err != nil {
		return err
	}
	return p.outbox.EnqueueTx(ctx, tx, row)
}

func (p *Postgres) Create(ctx context.Context, eventID string, n parcel.Parcel) (made bool, err error) {
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		made = false
		if fresh, err := firstSight(ctx, tx, eventID); err != nil || !fresh {
			return err
		}
		if err := lockUsers(ctx, tx, n.BuyerID, n.SellerID); err != nil {
			return err
		}
		if n.BuyerID, err = unlessErased(ctx, tx, n.BuyerID); err != nil {
			return err
		}
		if n.SellerID, err = unlessErased(ctx, tx, n.SellerID); err != nil {
			return err
		}
		at := now()
		n.State, n.Version, n.Attempts, n.CreatedAt, n.LastMovedAt = parcel.AwaitingPickup, 1, 0, at, at
		tag, err := tx.Exec(ctx, `INSERT INTO parcels (`+columns+`)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`+toBuyerOnly,
			n.Code, n.Direction, n.OrderID, n.ReturnID, n.BuyerID, n.SellerID, n.ShopID, n.State, n.Version, n.Attempts,
			n.FromProvince, n.ToProvince, n.AmountToCollect, n.GoodsValue, n.Currency, n.PromisedAt, n.LastMovedAt, n.DeliveredAt, n.CreatedAt)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return parcel.ErrCodeTaken
		}
		if err != nil {
			return fmt.Errorf("store parcel: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		made = true
		return p.record(ctx, tx, n, parcel.Event{Version: n.Version, State: n.State, OccurredAt: at}, eventID)
	})
	return made && err == nil, err
}

func scan(row pgx.CollectableRow) (parcel.Parcel, error) {
	var p parcel.Parcel
	err := row.Scan(&p.Code, &p.Direction, &p.OrderID, &p.ReturnID, &p.BuyerID, &p.SellerID, &p.ShopID, &p.State, &p.Version, &p.Attempts,
		&p.FromProvince, &p.ToProvince, &p.AmountToCollect, &p.GoodsValue, &p.Currency, &p.PromisedAt, &p.LastMovedAt, &p.DeliveredAt, &p.CreatedAt)
	p.LastMovedAt, p.CreatedAt = p.LastMovedAt.UTC(), p.CreatedAt.UTC()
	return p, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func query(ctx context.Context, q querier, rest string, args ...any) ([]parcel.Parcel, error) {
	rows, err := q.Query(ctx, `SELECT `+columns+` FROM parcels `+rest, args...)
	if err != nil {
		return nil, fmt.Errorf("query parcels: %w", err)
	}
	return pgx.CollectRows(rows, scan)
}

func one(ctx context.Context, q querier, rest, code string) (parcel.Parcel, error) {
	found, err := query(ctx, q, rest, code)
	if err != nil {
		return parcel.Parcel{}, err
	}
	if len(found) == 0 {
		return parcel.Parcel{}, parcel.ErrNotFound
	}
	return found[0], nil
}

func (p *Postgres) Move(ctx context.Context, c MoveCommand) (moved parcel.Parcel, err error) {
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockUsers(ctx, tx, c.ActorID); err != nil {
			return err
		}
		current, err := one(ctx, tx, `WHERE code = $1 FOR UPDATE`, c.Code)
		if err != nil {
			return err
		}
		var past parcel.Event
		err = tx.QueryRow(ctx, `SELECT version, state, reason, note FROM parcel_events WHERE parcel_code = $1 AND request_key = $2`,
			c.Code, c.RequestKey).Scan(&past.Version, &past.State, &past.Reason, &past.Note)
		switch {
		case err == nil:
			if past.State != c.To || past.Reason != c.Reason || past.Note != c.Note || past.Version != c.ExpectedVersion+1 {
				return parcel.ErrMoveNotAllowed
			}
			moved = current
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("look up request key: %w", err)
		}
		if current.Version != c.ExpectedVersion {
			return parcel.ErrVersionChanged
		}
		at := now()
		next, err := parcel.Apply(current, c.To, c.Reason, at)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE parcels SET state = $4, version = $5, attempts = $6, last_moved_at = $7, delivered_at = $8
			WHERE code = $1 AND version = $2 AND state = $3`,
			c.Code, current.Version, current.State, next.State, next.Version, next.Attempts, next.LastMovedAt, next.DeliveredAt)
		if err != nil {
			return fmt.Errorf("move parcel: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return parcel.ErrVersionChanged
		}
		if next.State == parcel.Delivered && next.AmountToCollect > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO cod_cash (parcel_code, amount, collected_at) VALUES ($1, $2, $3)`,
				next.Code, next.AmountToCollect, at); err != nil {
				return fmt.Errorf("store collected cash: %w", err)
			}
		}
		moved = next
		actorID, err := unlessErased(ctx, tx, c.ActorID)
		if err != nil {
			return err
		}
		return p.record(ctx, tx, next, parcel.Event{
			Version: next.Version, State: next.State, Reason: c.Reason, Note: c.Note, ActorID: actorID, OccurredAt: at,
		}, c.RequestKey)
	})
	if err != nil {
		return parcel.Parcel{}, err
	}
	return moved, nil
}

func (p *Postgres) Get(ctx context.Context, code string) (parcel.Parcel, []parcel.Event, error) {
	found, err := one(ctx, p.pool, `WHERE code = $1`, code)
	if err != nil {
		return parcel.Parcel{}, nil, err
	}
	rows, err := p.pool.Query(ctx, `SELECT version, state, reason, note, actor_id, created_at FROM parcel_events
		WHERE parcel_code = $1 AND version <= $2 ORDER BY version`, code, found.Version)
	if err != nil {
		return parcel.Parcel{}, nil, fmt.Errorf("query parcel events: %w", err)
	}
	history, err := pgx.CollectRows(rows, pgx.RowToStructByPos[parcel.Event])
	if err != nil {
		return parcel.Parcel{}, nil, fmt.Errorf("read parcel events: %w", err)
	}
	return found, history, nil
}

func (p *Postgres) ByOrder(ctx context.Context, orderID string) ([]parcel.Parcel, error) {
	return query(ctx, p.pool, `WHERE order_id = $1 ORDER BY created_at, code`, orderID)
}

func (p *Postgres) List(ctx context.Context, f Filter) ([]parcel.Parcel, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	add := func(condition string) { where = append(where, condition) }
	if len(f.States) > 0 {
		add("state = ANY(" + arg(f.States) + ")")
	}
	if f.ToProvince != 0 {
		add("to_province = " + arg(f.ToProvince))
	}
	if f.ShopID != "" {
		add("shop_id = " + arg(f.ShopID))
	}
	if f.CreatedFrom != nil {
		add("created_at >= " + arg(*f.CreatedFrom))
	}
	if f.CreatedTo != nil {
		add("created_at < " + arg(*f.CreatedTo))
	}
	if f.LateOnly || f.StuckOnly {
		add("state <> ALL(" + arg(parcel.FinalStates()) + ")")
	}
	if f.LateOnly {
		add("promised_at < " + arg(f.Now))
	}
	if f.StuckOnly {
		add("last_moved_at < " + arg(f.StuckBefore))
	}
	if f.Search != "" {
		n := arg(f.Search)
		add("(code = " + n + " OR order_id = " + n + ")")
	}
	rest := ""
	if len(where) > 0 {
		rest = "WHERE " + strings.Join(where, " AND ")
	}
	rest += " ORDER BY created_at DESC, code LIMIT " + arg(f.Limit) + " OFFSET " + arg(f.Offset)
	return query(ctx, p.pool, rest, args...)
}

func (p *Postgres) Stats(ctx context.Context, at, stuckBefore, dayStart time.Time) (Stats, error) {
	rows, err := p.pool.Query(ctx, `SELECT state, count(*),
		count(*) FILTER (WHERE promised_at < $1 AND state <> ALL($4)),
		count(*) FILTER (WHERE last_moved_at < $2 AND state <> ALL($4)),
		count(*) FILTER (WHERE delivered_at >= $3)
		FROM parcels GROUP BY state`, at, stuckBefore, dayStart, parcel.FinalStates())
	if err != nil {
		return Stats{}, fmt.Errorf("count parcels: %w", err)
	}
	out := Stats{ByState: map[parcel.State]int64{}}
	var state parcel.State
	var all, late, stuck, delivered int64
	_, err = pgx.ForEachRow(rows, []any{&state, &all, &late, &stuck, &delivered}, func() error {
		out.ByState[state] = all
		out.Late += late
		out.Stuck += stuck
		out.DeliveredToday += delivered
		return nil
	})
	if err != nil {
		return Stats{}, fmt.Errorf("count parcels: %w", err)
	}
	return out, nil
}

func (p *Postgres) Erase(ctx context.Context, eventID, userID string) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockUsers(ctx, tx, userID); err != nil {
			return err
		}
		if fresh, err := firstSight(ctx, tx, eventID); err != nil || !fresh {
			return err
		}
		hash := userHash(userID)
		if _, err := tx.Exec(ctx, `INSERT INTO erased_users (user_hash, erased_at) VALUES ($1, $2) ON CONFLICT DO NOTHING`, hash, now()); err != nil {
			return fmt.Errorf("mark erased user: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE parcel_events e SET note = '' FROM parcels p
			WHERE p.code = e.parcel_code AND (p.buyer_id = $1 OR p.seller_id = $1) AND e.note <> ''`, userID); err != nil {
			return fmt.Errorf("erase parcel notes: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE parcels SET buyer_id = $2 WHERE buyer_id = $1`, userID, hash); err != nil {
			return fmt.Errorf("erase buyer: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE parcels SET seller_id = $2 WHERE seller_id = $1`, userID, hash); err != nil {
			return fmt.Errorf("erase seller: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE parcel_events SET actor_id = $2 WHERE actor_id = $1`, userID, hash); err != nil {
			return fmt.Errorf("erase actor: %w", err)
		}
		return nil
	})
}

func (p *Postgres) Purge(ctx context.Context, before time.Time) error {
	if _, err := p.pool.Exec(ctx, `DELETE FROM erased_users WHERE erased_at < $1`, before); err != nil {
		return fmt.Errorf("purge erased users: %w", err)
	}
	if _, err := p.pool.Exec(ctx, `DELETE FROM processed_events WHERE processed_at < $1`, before); err != nil {
		return fmt.Errorf("purge processed events: %w", err)
	}
	return nil
}
