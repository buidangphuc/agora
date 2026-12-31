package parcel

import "time"

func Final(State) bool { return false }

func FinalStates() []State { return nil }

func Allowed(Parcel) []State { return nil }

func Apply(p Parcel, _ State, _ Reason, _ time.Time) (Parcel, error) { return p, ErrMoveNotAllowed }
