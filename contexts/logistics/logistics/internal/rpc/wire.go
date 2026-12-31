package rpc

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

func stateWire(s parcel.State) logisticsv1.ParcelState {
	v, _ := enumtext.Parse[logisticsv1.ParcelState](string(s))
	return v
}

func reasonWire(r parcel.Reason) logisticsv1.ParcelReason {
	v, _ := enumtext.Parse[logisticsv1.ParcelReason](string(r))
	return v
}

func directionWire(d parcel.Direction) logisticsv1.ParcelDirection {
	v, _ := enumtext.Parse[logisticsv1.ParcelDirection](string(d))
	return v
}

func stamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func parcelWire(p parcel.Parcel) *logisticsv1.Parcel {
	out := &logisticsv1.Parcel{
		Code: p.Code, Direction: directionWire(p.Direction), OrderId: p.OrderID, ReturnId: p.ReturnID,
		BuyerId: p.BuyerID, SellerId: p.SellerID, ShopId: p.ShopID, State: stateWire(p.State),
		Version: p.Version, Attempts: p.Attempts,
		FromProvince: identityv1.Province(p.FromProvince), ToProvince: identityv1.Province(p.ToProvince),
		AmountToCollect: p.AmountToCollect, GoodsValue: p.GoodsValue, Currency: p.Currency,
		PromisedAt: stamp(p.PromisedAt), LastMovedAt: timestamppb.New(p.LastMovedAt), DeliveredAt: stamp(p.DeliveredAt),
	}
	for _, s := range parcel.Allowed(p) {
		out.AllowedMoves = append(out.AllowedMoves, stateWire(s))
	}
	return out
}

func eventWire(e parcel.Event) *logisticsv1.ParcelEvent {
	return &logisticsv1.ParcelEvent{
		Version: e.Version, State: stateWire(e.State), Reason: reasonWire(e.Reason),
		Note: e.Note, ActorId: e.ActorID, OccurredAt: timestamppb.New(e.OccurredAt),
	}
}

func trackingWire(p parcel.Parcel, history []parcel.Event) *logisticsv1.Tracking {
	out := &logisticsv1.Tracking{
		Code: p.Code, Direction: directionWire(p.Direction), State: stateWire(p.State), Attempts: p.Attempts,
		FromProvince: identityv1.Province(p.FromProvince), ToProvince: identityv1.Province(p.ToProvince),
		PromisedAt: stamp(p.PromisedAt), DeliveredAt: stamp(p.DeliveredAt),
	}
	for _, e := range history {
		out.Steps = append(out.Steps, &logisticsv1.TrackingStep{
			State: stateWire(e.State), Reason: reasonWire(e.Reason), OccurredAt: timestamppb.New(e.OccurredAt),
		})
	}
	return out
}
