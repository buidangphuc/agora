package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type UndoInput struct {
	Order  Order
	Claims []OrderReturn
	Undos  []Undo
}

func readUndoInput(ctx context.Context, q rowQuerier, o Order) (UndoInput, error) {
	in := UndoInput{Order: o}
	rows, err := q.Query(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE order_id = $1 ORDER BY created_at DESC, id DESC`, o.ID)
	if err != nil {
		return UndoInput{}, fmt.Errorf("read the returns of order %q: %w", o.ID, err)
	}
	if in.Claims, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderReturn, error) {
		var r OrderReturn
		return r, scanReturn(row, &r)
	}); err != nil {
		return UndoInput{}, fmt.Errorf("read the returns of order %q: %w", o.ID, err)
	}
	rows, err = q.Query(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE order_id = $1 ORDER BY seq`, o.ID)
	if err != nil {
		return UndoInput{}, fmt.Errorf("read the undos of order %q: %w", o.ID, err)
	}
	if in.Undos, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Undo, error) {
		var u Undo
		return u, scanUndo(row, &u)
	}); err != nil {
		return UndoInput{}, fmt.Errorf("read the undos of order %q: %w", o.ID, err)
	}
	if in.Order.Items, err = loadOrderItems(ctx, q, o.ID); err != nil {
		return UndoInput{}, fmt.Errorf("read the items of order %q: %w", o.ID, err)
	}
	claimLines, err := readClaimLines(ctx, q, `r.order_id = $1`, o.ID)
	if err != nil {
		return UndoInput{}, fmt.Errorf("read the return lines of order %q: %w", o.ID, err)
	}
	undoLines, err := readUndoLines(ctx, q, `u.order_id = $1`, o.ID)
	if err != nil {
		return UndoInput{}, fmt.Errorf("read the undo lines of order %q: %w", o.ID, err)
	}
	holds, err := readHolds(ctx, q, []string{o.ID})
	if err != nil {
		return UndoInput{}, err
	}
	in.addLines(claimLines, undoLines)
	in.addHolds(holds)
	in.attach()
	return in, nil
}

func readClaimLines(ctx context.Context, q rowQuerier, where string, arg any) (map[string][]ClaimLine, error) {
	rows, err := q.Query(ctx, `SELECT l.return_id, l.order_item_id, l.quantity FROM order_return_lines l JOIN order_returns r ON r.id = l.return_id WHERE `+where, arg)
	if err != nil {
		return nil, err
	}
	out := map[string][]ClaimLine{}
	var id string
	var line ClaimLine
	_, err = pgx.ForEachRow(rows, []any{&id, &line.ItemID, &line.Quantity}, func() error {
		out[id] = append(out[id], line)
		return nil
	})
	return out, err
}

func readUndoLines(ctx context.Context, q rowQuerier, where string, arg any) (map[string][]UndoLine, error) {
	rows, err := q.Query(ctx, `SELECT l.undo_id, l.order_item_id, l.quantity, l.goods_value, l.counts_as_undone, l.restock_quantity
		FROM order_undo_lines l JOIN order_undos u ON u.id = l.undo_id WHERE `+where, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]UndoLine{}
	for rows.Next() {
		var id string
		var line UndoLine
		if err := rows.Scan(&id, &line.ItemID, &line.Quantity, &line.GoodsValue, &line.CountsAsUndone, &line.Restock); err != nil {
			return nil, err
		}
		out[id] = append(out[id], line)
	}
	return out, rows.Err()
}

func (in *UndoInput) addLines(claims map[string][]ClaimLine, undos map[string][]UndoLine) {
	at := make(map[string]int, len(in.Order.Items))
	for i, item := range in.Order.Items {
		at[item.ID] = i
	}
	for i := range in.Claims {
		lines := claims[in.Claims[i].ID]
		slices.SortFunc(lines, func(a, b ClaimLine) int { return at[a.ItemID] - at[b.ItemID] })
		in.Claims[i].Lines = lines
	}
	for i := range in.Undos {
		lines := undos[in.Undos[i].ID]
		slices.SortFunc(lines, func(a, b UndoLine) int { return at[a.ItemID] - at[b.ItemID] })
		in.Undos[i].Lines = lines
	}
}

func (in *UndoInput) attach() {
	for i := range in.Claims {
		for j := range in.Undos {
			if in.Undos[j].ReturnID == in.Claims[i].ID {
				in.Claims[i].Undo = &in.Undos[j]
			}
		}
	}
}

func (in UndoInput) Claim(id string) *OrderReturn {
	for i := range in.Claims {
		if in.Claims[i].ID == id {
			return &in.Claims[i]
		}
	}
	return nil
}

func (in UndoInput) reserved(except string, ask []int64, held Holds, disputableAt *time.Time) (goods, shipping int64) {
	undone, open := in.undone(), in.openUnits(except)
	for i, item := range in.Order.Items {
		from := undone[i]
		if ask != nil {
			from += ask[i]
		}
		goods += worthOfUnits(item, from, open[i])
	}
	var largest int64
	for _, r := range in.Claims {
		if r.ID == except {
			continue
		}
		if isOpenClaim(r) {
			shipping += r.ShippingAmount
			if r.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS {
				goods += r.GoodsAmount
			}
		}
		if disputableAt != nil && r.Status == ReturnStatusRejected && CanEscalate(r, in.Order, *disputableAt) {
			largest = max(largest, FullAward(in, r, orderv1.UndoActor_UNDO_ACTOR_DISPUTE).Goods)
		}
	}
	for _, hold := range held {
		goods += hold.AwardGoods
		shipping += hold.AwardShipping
	}
	return max(goods, largest), shipping
}

func (in UndoInput) awardUnits(award *ClaimAward) []int64 {
	if award == nil {
		return nil
	}
	lines := make([]ClaimLine, len(award.Lines))
	for i, line := range award.Lines {
		lines[i] = ClaimLine{ItemID: line.ItemID, Quantity: line.Quantity}
	}
	return in.unitsOf(lines)
}

func (in UndoInput) held(ask UndoAsk) (goods, shipping int64) {
	switch {
	case ask.Goodwill != nil:
		var disputableAt *time.Time
		if in.Order.PaidAt == nil {
			disputableAt = &ask.At
		}
		return in.reserved("", nil, in.openHolds(), disputableAt)
	case ask.Return != nil:
		var holds Holds
		switch claim := in.Claim(ask.Return.ID); {
		case claim == nil:
			holds = in.openHolds()
		case claim.Status == ReturnStatusRejected:
			_, holds = in.behindEarlierHolds(*claim)
		}
		return in.reserved(ask.Return.ID, in.awardUnits(ask.Award), holds, nil)
	}
	return 0, 0
}

func (in UndoInput) bound(ask UndoAsk) (goods, shipping int64) {
	if ask.Goodwill == nil && ask.Return != nil &&
		slices.ContainsFunc(in.Claims, func(r OrderReturn) bool { return r.ID == ask.Return.ID && isOpenClaim(r) }) {
		return 0, 0
	}
	return in.held(ask)
}

func (in UndoInput) before(ask UndoAsk) Before {
	var before Before
	before.ReservedGoods, before.ReservedShipping = in.bound(ask)
	before.GoodsClosed = slices.ContainsFunc(in.Undos, func(u Undo) bool { return u.AllGoodsUndone })
	before.Units, before.NotCounted = in.undoneUnits()
	return before
}

func (in UndoInput) undoneUnits() (units, notCounted []int64) {
	for _, u := range in.Undos {
		for _, line := range u.Lines {
			i, ok := in.Order.lineOf(line.ItemID)
			if !ok {
				continue
			}
			if units == nil {
				units, notCounted = make([]int64, len(in.Order.Items)), make([]int64, len(in.Order.Items))
			}
			units[i] += int64(line.Quantity)
			if !line.CountsAsUndone {
				notCounted[i] += int64(line.Quantity)
			}
		}
	}
	return units, notCounted
}

func (in UndoInput) Left(ask UndoAsk) (goods, shipping int64) {
	heldGoods, heldShipping := in.bound(ask)
	o := in.Order
	return max(0, o.GoodsPaid-o.UndoneGoods-heldGoods), max(0, o.ShippingPaid-o.UndoneShipping-heldShipping)
}

func PlanDecision(in UndoInput, ask UndoAsk) (DecidedUndo, error) {
	return PlanUndo(in.Order, ask, in.before(ask))
}

func PlanGoodwill(in UndoInput, actor orderv1.UndoActor, g Goodwill, now time.Time) (DecidedUndo, *OrderReturn, error) {
	o := in.Order
	ask := UndoAsk{Actor: actor, Goodwill: &g, At: now}
	reserved := in.before(ask)
	if err := CheckGoodwill(o, g, reserved.ReservedGoods, reserved.ReservedShipping); err != nil {
		return DecidedUndo{}, nil, err
	}
	if o.PaidAt == nil {
		claim := g.Claim(o)
		claim.CreatedAt, claim.UpdatedAt, claim.StatusChangedAt = now, now, now
		ask.Return = &claim
	}
	d, err := PlanDecision(in, ask)
	if err != nil {
		return DecidedUndo{}, nil, err
	}
	if LeavesNothingToShip(o, d) {
		return DecidedUndo{}, nil, ErrCancelInstead
	}
	return d, ask.Return, nil
}

func (r *PostgresOrderRepository) ReadUndoInput(ctx context.Context, orderID string) (UndoInput, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return UndoInput{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1`, orderID), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UndoInput{}, ErrOrderNotFound
		}
		return UndoInput{}, fmt.Errorf("read order %q: %w", orderID, err)
	}
	return readUndoInput(ctx, tx, o)
}

type UndoReader interface {
	ReadUndoInput(ctx context.Context, orderID string) (UndoInput, error)
}

var _ UndoReader = (*PostgresOrderRepository)(nil)
