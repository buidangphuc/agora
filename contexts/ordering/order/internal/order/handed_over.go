package order

import "errors"

var (
	ErrNotHandedOver   = errors.New("the order is not with the carrier")
	ErrShipFromUnknown = errors.New("the place the order is sent from is not known")
)
