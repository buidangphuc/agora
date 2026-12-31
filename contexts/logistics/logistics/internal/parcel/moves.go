package parcel

import (
	"slices"
	"time"
)

type move struct {
	from, to        State
	needsReason     bool
	sameProvince    bool
	belowMaxAttempt bool
}

var moves = []move{
	{from: AwaitingPickup, to: PickedUp},
	{from: AwaitingPickup, to: Cancelled, needsReason: true},
	{from: PickedUp, to: InTransit},
	{from: PickedUp, to: OutForDelivery, sameProvince: true},
	{from: PickedUp, to: Lost},
	{from: PickedUp, to: Damaged},
	{from: InTransit, to: OutForDelivery},
	{from: InTransit, to: Lost},
	{from: InTransit, to: Damaged},
	{from: OutForDelivery, to: Delivered},
	{from: OutForDelivery, to: DeliveryFailed, needsReason: true},
	{from: OutForDelivery, to: Lost},
	{from: OutForDelivery, to: Damaged},
	{from: DeliveryFailed, to: OutForDelivery, belowMaxAttempt: true},
	{from: DeliveryFailed, to: Returning},
	{from: DeliveryFailed, to: Lost},
	{from: DeliveryFailed, to: Damaged},
	{from: Returning, to: Returned},
	{from: Returning, to: Lost},
	{from: Returning, to: Damaged},
}

func (m move) open(p Parcel) bool {
	return m.from == p.State &&
		(!m.sameProvince || p.FromProvince == p.ToProvince) &&
		(!m.belowMaxAttempt || p.Attempts < MaxAttempts)
}

func Final(s State) bool {
	return !slices.ContainsFunc(moves, func(m move) bool { return m.from == s })
}

func FinalStates() []State {
	var out []State
	for _, s := range States {
		if Final(s) {
			out = append(out, s)
		}
	}
	return out
}

func Allowed(p Parcel) []State {
	var out []State
	for _, m := range moves {
		if m.open(p) {
			out = append(out, m.to)
		}
	}
	return out
}

func Apply(p Parcel, to State, reason Reason, at time.Time) (Parcel, error) {
	i := slices.IndexFunc(moves, func(m move) bool { return m.to == to && m.open(p) })
	if i < 0 {
		return p, ErrMoveNotAllowed
	}
	if moves[i].needsReason && reason == NoReason {
		return p, ErrReasonRequired
	}
	p.State = to
	p.Version++
	p.LastMovedAt = at
	switch to {
	case DeliveryFailed:
		p.Attempts++
	case Delivered:
		p.DeliveredAt = &at
	}
	return p, nil
}
