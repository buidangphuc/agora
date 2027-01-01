package store

import "slices"

// ReturnMover is the class of actor that may give a claim a status.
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

// ReturnTransitions is the status table of a claim.
var ReturnTransitions = []ReturnTransition{
	{ReturnStatusPending, ReturnStatusApproved, []ReturnMover{MoverSeller, MoverSystem, MoverDispute}},
	{ReturnStatusPending, ReturnStatusRejected, []ReturnMover{MoverSeller}},
	{ReturnStatusApproved, ReturnStatusRefundDecided, []ReturnMover{MoverSeller, MoverDispute, MoverSystem}},
	{ReturnStatusApproved, ReturnStatusRejected, []ReturnMover{MoverSeller}},
	{ReturnStatusPending, ReturnStatusRefundDecided, []ReturnMover{MoverDispute}},
	{ReturnStatusRejected, ReturnStatusRefundDecided, []ReturnMover{MoverDispute}},
}

// ReturnMayMove tells whether mover may move a claim from one status to another.
func ReturnMayMove(from, to ReturnStatus, mover ReturnMover) bool {
	return slices.ContainsFunc(ReturnTransitions, func(t ReturnTransition) bool {
		return t.From == from && t.To == to && slices.Contains(t.Movers, mover)
	})
}
