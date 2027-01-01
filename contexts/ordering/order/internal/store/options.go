package store

import (
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type OrderSettings struct {
	AutoCompleteAfter time.Duration
	ReturnWindow      time.Duration
	ShipByAfter       time.Duration
}

func ResolveOrderOptions(opts ...OrderRepoOption) OrderSettings {
	c := newOrderRepoConfig(opts)
	return OrderSettings{AutoCompleteAfter: c.autoCompleteAfter, ReturnWindow: c.returnWindow, ShipByAfter: c.shipByAfter}
}

type StatusSettings struct {
	CancelReason int32
	CompletedBy  int32
	CancelBearer orderv1.UndoBearer
	ParcelCode   string
	CancelBy     string
}

func ResolveStatusOptions(opts ...StatusOption) StatusSettings {
	c := newStatusConfig(opts)
	return StatusSettings{CancelReason: c.cancelReason, CompletedBy: c.completedBy, CancelBearer: c.cancelBearer, ParcelCode: c.parcelCode, CancelBy: c.cancelBy}
}

func ResolveReturnAutoApproveAfter(opts ...ReturnRepoOption) time.Duration {
	return newReturnRepoConfig(opts).autoApproveAfter
}

func ResolveReturnAutoRefundAfter(opts ...ReturnRepoOption) time.Duration {
	return newReturnRepoConfig(opts).autoRefundAfter
}

func StampAfter(t time.Time, d time.Duration) *time.Time { return stampAfter(t, d) }
