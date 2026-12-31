package parcel_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

var allowed = map[parcel.State][]parcel.State{
	parcel.AwaitingPickup: {parcel.PickedUp, parcel.Cancelled},
	parcel.PickedUp:       {parcel.InTransit, parcel.OutForDelivery, parcel.Lost, parcel.Damaged},
	parcel.InTransit:      {parcel.OutForDelivery, parcel.Lost, parcel.Damaged},
	parcel.OutForDelivery: {parcel.Delivered, parcel.DeliveryFailed, parcel.Lost, parcel.Damaged},
	parcel.DeliveryFailed: {parcel.OutForDelivery, parcel.Returning, parcel.Lost, parcel.Damaged},
	parcel.Returning:      {parcel.Returned, parcel.Lost, parcel.Damaged},
}

func at(state parcel.State) parcel.Parcel {
	return parcel.Parcel{State: state, Version: 4, FromProvince: 1, ToProvince: 1}
}

func TestEveryPairOfStates(t *testing.T) {
	now := time.Now()
	for _, from := range parcel.States {
		for _, to := range parcel.States {
			got, err := parcel.Apply(at(from), to, parcel.Other, now)
			want := slices.Contains(allowed[from], to)
			if want != (err == nil) {
				t.Errorf("%s -> %s: err = %v, want allowed %v", from, to, err, want)
				continue
			}
			if !want {
				if !errors.Is(err, parcel.ErrMoveNotAllowed) {
					t.Errorf("%s -> %s: err = %v", from, to, err)
				}
				continue
			}
			if got.State != to || got.Version != 5 || !got.LastMovedAt.Equal(now) {
				t.Errorf("%s -> %s: parcel = %+v", from, to, got)
			}
		}
		if got := parcel.Allowed(at(from)); !slices.Equal(got, allowed[from]) {
			t.Errorf("Allowed(%s) = %v, want %v", from, got, allowed[from])
		}
		if parcel.Final(from) != (len(allowed[from]) == 0) {
			t.Errorf("Final(%s) = %v", from, parcel.Final(from))
		}
	}
	if got, want := parcel.FinalStates(), []parcel.State{parcel.Delivered, parcel.Returned, parcel.Cancelled, parcel.Lost, parcel.Damaged}; !slices.Equal(got, want) {
		t.Errorf("FinalStates = %v, want %v", got, want)
	}
}

func TestPickedUpGoesStraightOutOnlyInOneProvince(t *testing.T) {
	p := at(parcel.PickedUp)
	p.ToProvince = 4
	if _, err := parcel.Apply(p, parcel.OutForDelivery, "", time.Now()); !errors.Is(err, parcel.ErrMoveNotAllowed) {
		t.Fatalf("err = %v, want not allowed", err)
	}
	if slices.Contains(parcel.Allowed(p), parcel.OutForDelivery) {
		t.Fatal("out for delivery is offered across provinces")
	}
}

func TestAFailedMoveNeedsAReason(t *testing.T) {
	for _, c := range []struct{ from, to parcel.State }{
		{parcel.OutForDelivery, parcel.DeliveryFailed},
		{parcel.AwaitingPickup, parcel.Cancelled},
	} {
		if _, err := parcel.Apply(at(c.from), c.to, parcel.NoReason, time.Now()); !errors.Is(err, parcel.ErrReasonRequired) {
			t.Errorf("%s -> %s without reason: %v", c.from, c.to, err)
		}
	}
}

func TestTheThirdFailedAttemptEndsRetries(t *testing.T) {
	p := at(parcel.OutForDelivery)
	for attempt := int32(1); attempt <= 3; attempt++ {
		failed, err := parcel.Apply(p, parcel.DeliveryFailed, parcel.NoAnswer, time.Now())
		if err != nil || failed.Attempts != attempt {
			t.Fatalf("attempt %d: %+v, %v", attempt, failed, err)
		}
		again, err := parcel.Apply(failed, parcel.OutForDelivery, "", time.Now())
		if attempt < 3 {
			if err != nil {
				t.Fatalf("retry after attempt %d: %v", attempt, err)
			}
			p = again
			continue
		}
		if !errors.Is(err, parcel.ErrMoveNotAllowed) {
			t.Fatalf("retry after the third attempt: %v", err)
		}
		if got := parcel.Allowed(failed); !slices.Equal(got, []parcel.State{parcel.Returning, parcel.Lost, parcel.Damaged}) {
			t.Fatalf("Allowed = %v", got)
		}
	}
}

func TestDeliveredKeepsItsTime(t *testing.T) {
	now := time.Now()
	got, err := parcel.Apply(at(parcel.OutForDelivery), parcel.Delivered, "", now)
	if err != nil || got.DeliveredAt == nil || !got.DeliveredAt.Equal(now) {
		t.Fatalf("parcel = %+v, %v", got, err)
	}
}

func values[E enumtext.Enum](d protoreflect.EnumDescriptor) []string {
	var out []string
	for i := 1; i < d.Values().Len(); i++ {
		out = append(out, enumtext.Of(E(d.Values().Get(i).Number())))
	}
	return out
}

func texts[S ~string](in []S) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		out = append(out, string(v))
	}
	return out
}

func TestConstantsAreTheContractEnums(t *testing.T) {
	for name, c := range map[string]struct{ got, want []string }{
		"state":     {texts(parcel.States), values[logisticsv1.ParcelState](logisticsv1.ParcelState(0).Descriptor())},
		"direction": {texts(parcel.Directions), values[logisticsv1.ParcelDirection](logisticsv1.ParcelDirection(0).Descriptor())},
		"reason":    {texts(parcel.Reasons), values[logisticsv1.ParcelReason](logisticsv1.ParcelReason(0).Descriptor())},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: Go %v, proto %v", name, c.got, c.want)
		}
	}
}
