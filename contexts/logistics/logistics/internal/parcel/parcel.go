package parcel

import (
	"errors"
	"time"
)

type State string

const (
	AwaitingPickup State = "awaiting_pickup"
	PickedUp       State = "picked_up"
	InTransit      State = "in_transit"
	OutForDelivery State = "out_for_delivery"
	Delivered      State = "delivered"
	DeliveryFailed State = "delivery_failed"
	Returning      State = "returning"
	Returned       State = "returned"
	Cancelled      State = "cancelled"
	Lost           State = "lost"
	Damaged        State = "damaged"
)

var States = []State{
	AwaitingPickup, PickedUp, InTransit, OutForDelivery, Delivered, DeliveryFailed, Returning, Returned, Cancelled, Lost, Damaged,
}

type Direction string

const (
	ToBuyer Direction = "to_buyer"
	ToShop  Direction = "to_shop"
)

var Directions = []Direction{ToBuyer, ToShop}

type Reason string

const (
	NoReason     Reason = ""
	NoAnswer     Reason = "no_answer"
	Refused      Reason = "refused"
	WrongAddress Reason = "wrong_address"
	Rescheduled  Reason = "rescheduled"
	PickupFailed Reason = "pickup_failed"
	Other        Reason = "other"
)

var Reasons = []Reason{NoAnswer, Refused, WrongAddress, Rescheduled, PickupFailed, Other}

const (
	MaxAttempts = 3
	MaxNote     = 200
)

var (
	ErrNotFound       = errors.New("parcel not found")
	ErrCodeTaken      = errors.New("parcel code is taken")
	ErrVersionChanged = errors.New("parcel was moved in the meantime")
	ErrMoveNotAllowed = errors.New("move not allowed")
	ErrReasonRequired = errors.New("reason required")
)

type Parcel struct {
	Code            string
	Direction       Direction
	OrderID         string
	ReturnID        string
	BuyerID         string
	SellerID        string
	ShopID          string
	State           State
	Version         int64
	Attempts        int32
	FromProvince    int32
	ToProvince      int32
	AmountToCollect int64
	GoodsValue      int64
	Currency        string
	PromisedAt      *time.Time
	LastMovedAt     time.Time
	DeliveredAt     *time.Time
	CreatedAt       time.Time
}

type Event struct {
	Version    int64
	State      State
	Reason     Reason
	Note       string
	ActorID    string
	OccurredAt time.Time
}
