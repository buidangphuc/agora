package store

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

const (
	maxClaimLines = 200
	maxClaimNote  = 500
)

var requestKeyForm = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

var (
	ErrInvalidClaim        = errors.New("the request is not a claim")
	ErrClaimedWithoutGoods = errors.New("money without goods is already claimed on the order")
	ErrReturnUnitsTaken    = errors.New("the units are not free to return")
	ErrRequestKeyTaken     = errors.New("the request key stands for another claim")
	ErrGoodsBackRecorded   = errors.New("other numbers of the goods that came back are stored")
)

type UnitsTaken struct {
	ItemID string
	Left   int32
}

func (e *UnitsTaken) Unwrap() error { return ErrReturnUnitsTaken }

func (e *UnitsTaken) Error() string {
	return fmt.Sprintf("%d units of line %q are free", e.Left, e.ItemID)
}

type ClaimAsk struct {
	Kind   orderv1.ReturnKind
	Reason orderv1.ReturnReason
	Note   string
	Lines  []ClaimLine
	Amount int64
	Key    string
}

var claimReasons = map[orderv1.ReturnKind][]orderv1.ReturnReason{
	orderv1.ReturnKind_RETURN_KIND_GOODS: {
		orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
		orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM, orderv1.ReturnReason_RETURN_REASON_DAMAGED,
		orderv1.ReturnReason_RETURN_REASON_OTHER,
	},
	orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY: {
		orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED, orderv1.ReturnReason_RETURN_REASON_DAMAGED,
		orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM,
		orderv1.ReturnReason_RETURN_REASON_OTHER,
	},
}

const (
	MaxClaimLines = maxClaimLines
	MaxClaimNote  = maxClaimNote
)

var (
	ErrClaimTooManyLines = invalidClaim("a return of goods names 1 to 200 lines and no amount")
	ErrClaimNoteTooLong  = invalidClaim("the note is too long")
)

// ClaimAboveError is ErrReturnExceedsRemainder with the amount that can still be claimed.
type ClaimAboveError struct{ Asked, Left int64 }

func (e *ClaimAboveError) Error() string {
	return fmt.Sprintf("%v: requested %d, remaining %d", ErrReturnExceedsRemainder, e.Asked, e.Left)
}

func (e *ClaimAboveError) Unwrap() error { return ErrReturnExceedsRemainder }

func invalidClaim(why string) error { return fmt.Errorf("%w: %s", ErrInvalidClaim, why) }

func (a ClaimAsk) CheckContent() error {
	reasons, known := claimReasons[a.Kind]
	switch {
	case !known:
		return invalidClaim("unknown kind")
	case !slices.Contains(reasons, a.Reason):
		return invalidClaim("the reason does not fit the kind")
	}
	if a.Kind == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY {
		if len(a.Lines) > 0 || a.Amount < 1 {
			return invalidClaim("money without goods names an amount above 0 and no lines")
		}
		return nil
	}
	if a.Amount == 0 && len(a.Lines) > maxClaimLines {
		return ErrClaimTooManyLines
	}
	if a.Amount != 0 || len(a.Lines) == 0 {
		return invalidClaim("a return of goods names 1 to 200 lines and no amount")
	}
	seen := map[string]bool{}
	for _, line := range a.Lines {
		if line.Quantity < 1 || seen[line.ItemID] {
			return invalidClaim("each line stands once, with 1 unit or more")
		}
		seen[line.ItemID] = true
	}
	return nil
}

func (a ClaimAsk) CheckRequest() error {
	if err := a.CheckContent(); err != nil {
		return err
	}
	switch {
	case utf8.RuneCountInString(a.Note) > maxClaimNote:
		return ErrClaimNoteTooLong
	case a.Reason == orderv1.ReturnReason_RETURN_REASON_OTHER && strings.TrimSpace(a.Note) == "":
		return invalidClaim("the reason needs a note")
	case !requestKeyForm.MatchString(a.Key):
		return invalidClaim("the request key has 1 to 64 of the allowed characters")
	}
	return nil
}

func AskOfClaim(r OrderReturn) ClaimAsk {
	ask := ClaimAsk{Kind: r.Kind, Reason: r.ReasonCode, Note: r.Reason, Lines: r.Lines, Key: r.RequestKey}
	if r.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS {
		ask.Amount = r.RefundAmount
	}
	return ask
}

func (a ClaimAsk) asks(r OrderReturn) bool {
	if a.Kind != r.Kind || a.Reason != r.ReasonCode || len(a.Lines) != len(r.Lines) {
		return false
	}
	if a.Kind == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY && a.Amount != r.RefundAmount {
		return false
	}
	return !slices.ContainsFunc(a.Lines, func(line ClaimLine) bool { return !slices.Contains(r.Lines, line) })
}

func (in UndoInput) Repeated(ask ClaimAsk) (OrderReturn, bool, error) {
	if ask.Key == "" {
		return OrderReturn{}, false, nil
	}
	i := slices.IndexFunc(in.Claims, func(r OrderReturn) bool { return r.RequestKey == ask.Key })
	if i < 0 {
		return OrderReturn{}, false, nil
	}
	if !ask.asks(in.Claims[i]) {
		return OrderReturn{}, false, ErrRequestKeyTaken
	}
	return in.Claims[i], true, nil
}

func BuyersFault(r orderv1.ReturnReason) bool {
	return r == orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND || r == orderv1.ReturnReason_RETURN_REASON_OTHER
}

func isOpenClaim(r OrderReturn) bool { return slices.Contains(openClaimStatuses, r.Status) }

func (in UndoInput) unitsOf(lines []ClaimLine) []int64 {
	units := make([]int64, len(in.Order.Items))
	for _, line := range lines {
		if i, ok := in.Order.lineOf(line.ItemID); ok {
			units[i] += int64(line.Quantity)
		}
	}
	return units
}

func (in UndoInput) openUnits(except string) []int64 {
	units := make([]int64, len(in.Order.Items))
	for _, r := range in.Claims {
		if r.ID == except || !isOpenClaim(r) || r.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS {
			continue
		}
		for i, n := range in.unitsOf(r.Lines) {
			units[i] += n
		}
	}
	return units
}

func (in UndoInput) undone() []int64 {
	units, _ := in.undoneUnits()
	if units == nil {
		return make([]int64, len(in.Order.Items))
	}
	return units
}

func (in UndoInput) Free(except string) []int32 {
	free := in.unclaimed(except)
	for _, r := range in.Claims {
		if r.ID == except || r.Status != ReturnStatusRejected || r.Holds.Open() == nil {
			continue
		}
		for _, line := range r.Lines {
			if i, ok := in.Order.lineOf(line.ItemID); ok {
				free[i] = max(0, free[i]-line.Quantity)
			}
		}
	}
	return free
}

func (in UndoInput) openHolds() Holds {
	var holds Holds
	for _, r := range in.Claims {
		if open := r.Holds.Open(); open != nil {
			holds = append(holds, *open)
		}
	}
	return holds
}

func (in UndoInput) unclaimed(except string) []int32 {
	free := make([]int32, len(in.Order.Items))
	for i, item := range in.Order.Items {
		free[i] = item.Quantity
	}
	take := func(itemID string, units int32) {
		if i, ok := in.Order.lineOf(itemID); ok {
			free[i] = max(0, free[i]-units)
		}
	}
	for _, u := range in.Undos {
		for _, line := range u.Lines {
			take(line.ItemID, line.Quantity)
		}
	}
	for _, r := range in.Claims {
		if r.ID == except || !isOpenClaim(r) || r.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS {
			continue
		}
		for _, line := range r.Lines {
			take(line.ItemID, line.Quantity)
		}
	}
	return free
}

func worthOfUnits(item OrderItem, from, units int64) int64 {
	quantity := int64(item.Quantity)
	return undocalc.Share(item.GoodsValue, from+units, quantity) - undocalc.Share(item.GoodsValue, from, quantity)
}

func (in UndoInput) ClaimLimit() int64 {
	reserved, _ := in.reserved("", nil, in.openHolds(), nil)
	return max(0, in.Order.GoodsPaid-in.Order.UndoneGoods-reserved)
}

func (in UndoInput) ClaimedWithoutGoods() bool {
	return slices.ContainsFunc(in.Claims, func(r OrderReturn) bool {
		return r.Kind == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY &&
			(isOpenClaim(r) || r.Status == ReturnStatusRefundDecided || r.Status == ReturnStatusRejected && r.Holds.Open() != nil) &&
			(r.Undo == nil || r.Undo.Kind != orderv1.UndoKind_UNDO_KIND_GOODWILL)
	})
}

func FullAward(in UndoInput, claim OrderReturn, actor orderv1.UndoActor) ClaimAward {
	if claim.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS {
		return ClaimAward{Goods: claim.GoodsAmount}
	}
	var award ClaimAward
	free, undone := in.unclaimed(claim.ID), in.undone()
	for i, item := range in.Order.Items {
		at := slices.IndexFunc(claim.Lines, func(l ClaimLine) bool { return l.ItemID == item.ID })
		if at < 0 || min(claim.Lines[at].Quantity, free[i]) < 1 {
			continue
		}
		n := min(claim.Lines[at].Quantity, free[i])
		award.Goods += worthOfUnits(item, undone[i], int64(n))
		award.Lines = append(award.Lines, AwardLine{ItemID: item.ID, Quantity: n, CountsAsUndone: true})
	}
	award.ShippingDue = len(award.Lines) > 0 && (actor == orderv1.UndoActor_UNDO_ACTOR_DISPUTE || !BuyersFault(claim.ReasonCode))
	return award
}

func PlanClaim(in UndoInput, ask ClaimAsk, now time.Time) (OrderReturn, error) {
	o := in.Order
	if err := checkReturnable(o.Status, o.ReturnWindowEndsAt, o.ReturnsClosedAt, o.DeliveredAt, now); err != nil {
		return OrderReturn{}, err
	}
	for _, line := range ask.Lines {
		if _, ok := o.lineOf(line.ItemID); !ok {
			return OrderReturn{}, invalidClaim("a line is not of the order")
		}
	}
	claim := OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: ReturnStatusPending,
		Kind: ask.Kind, ReasonCode: ask.Reason, Reason: ask.Note, RequestKey: ask.Key,
	}
	if ask.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS {
		switch limit := in.ClaimLimit(); {
		case limit == 0:
			return OrderReturn{}, ErrNoReturnableRemainder
		case ask.Amount > limit:
			return OrderReturn{}, &ClaimAboveError{Asked: ask.Amount, Left: limit}
		}
		claim.RefundAmount, claim.GoodsAmount = ask.Amount, ask.Amount
		return claim, nil
	}
	if in.ClaimedWithoutGoods() {
		return OrderReturn{}, ErrClaimedWithoutGoods
	}
	claim.Lines = slices.Clone(ask.Lines)
	slices.SortFunc(claim.Lines, func(a, b ClaimLine) int {
		i, _ := o.lineOf(a.ItemID)
		j, _ := o.lineOf(b.ItemID)
		return i - j
	})
	free := in.Free("")
	for _, line := range claim.Lines {
		if i, _ := o.lineOf(line.ItemID); line.Quantity > free[i] {
			return OrderReturn{}, &UnitsTaken{ItemID: line.ItemID, Left: free[i]}
		}
	}
	award := FullAward(in, claim, orderv1.UndoActor_UNDO_ACTOR_SELLER)
	d, err := PlanDecision(in, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &claim, Award: &award})
	if err != nil {
		return OrderReturn{}, err
	}
	claim.GoodsAmount, claim.ShippingAmount, claim.RefundAmount = d.Undo.Goods, d.Undo.Shipping, d.Undo.Value
	if claim.RefundAmount == 0 && o.GoodsPaid > 0 {
		return OrderReturn{}, ErrNoReturnableRemainder
	}
	return claim, nil
}

func PlanRuling(in UndoInput, claim OrderReturn) (ClaimAward, error) {
	view, _ := in.behindEarlierHolds(claim)
	award, err := rulingAward(in, view, claim)
	if !errors.Is(err, ErrNoReturnableRemainder) {
		return award, err
	}
	alone := in
	alone.Claims = []OrderReturn{claim}
	switch _, free := rulingAward(alone, alone, claim); {
	case free == nil:
		return ClaimAward{}, ErrRulingWaits
	case !errors.Is(free, ErrNoReturnableRemainder):
		return ClaimAward{}, free
	}
	return ClaimAward{}, err
}

func rulingAward(in, view UndoInput, claim OrderReturn) (ClaimAward, error) {
	award := FullAward(view, claim, orderv1.UndoActor_UNDO_ACTOR_DISPUTE)
	if claim.Kind == orderv1.ReturnKind_RETURN_KIND_GOODS && len(award.Lines) == 0 {
		return ClaimAward{}, ErrNoReturnableRemainder
	}
	d, err := PlanDecision(in, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: &claim, Award: &award})
	if err != nil {
		return ClaimAward{}, err
	}
	o, u := in.Order, d.Undo
	refused := u.Value == 0 && (o.GoodsPaid > 0 || claim.Kind != orderv1.ReturnKind_RETURN_KIND_GOODS) ||
		u.Goods == 0 && o.UndoneGoods < o.GoodsPaid
	if refused {
		return ClaimAward{}, ErrNoReturnableRemainder
	}
	return award, nil
}

func CanRequestReturn(in UndoInput, now time.Time) bool {
	if CheckReturnable(in.Order, now) != nil || in.Order.ReturnsClosedAt != nil {
		return false
	}
	if _, err := in.Order.calc(); err != nil {
		return false
	}
	if in.ClaimLimit() > 0 {
		return true
	}
	ask := ClaimAsk{Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, Reason: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE}
	for i, n := range in.Free("") {
		if n > 0 {
			ask.Lines = append(ask.Lines, ClaimLine{ItemID: in.Order.Items[i].ID, Quantity: n})
		}
	}
	if len(ask.Lines) == 0 {
		return false
	}
	_, err := PlanClaim(in, ask, now)
	return err == nil
}
