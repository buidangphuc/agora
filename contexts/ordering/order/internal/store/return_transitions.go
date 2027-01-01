package store

import "slices"

type ReturnMover int

const (
	MoverSeller ReturnMover = iota + 1
	MoverSystem
	MoverDispute
)

type ReturnTransition struct {
	From, To ReturnStatus
	Movers   []ReturnMover
}

var ReturnTransitions = []ReturnTransition{
	{ReturnStatusPending, ReturnStatusApproved, []ReturnMover{MoverSeller, MoverSystem, MoverDispute}},
	{ReturnStatusPending, ReturnStatusRejected, []ReturnMover{MoverSeller}},
	{ReturnStatusApproved, ReturnStatusRefundDecided, []ReturnMover{MoverSeller, MoverDispute, MoverSystem}},
	{ReturnStatusApproved, ReturnStatusRejected, []ReturnMover{MoverSeller}},
	{ReturnStatusPending, ReturnStatusRefundDecided, []ReturnMover{MoverDispute}},
	{ReturnStatusRejected, ReturnStatusRefundDecided, []ReturnMover{MoverDispute}},
}

func ReturnMayMove(from, to ReturnStatus, mover ReturnMover) bool {
	return slices.ContainsFunc(ReturnTransitions, func(t ReturnTransition) bool {
		return t.From == from && t.To == to && slices.Contains(t.Movers, mover)
	})
}
