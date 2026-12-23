package order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

// ── Shipment & Logistics Tracking ──

const defaultCarrier = "SPX"

func (s *OrderService) CreateShipment(ctx context.Context, orderID, carrier, trackingCode string) (store.Shipment, error) {
	if orderID == "" {
		return store.Shipment{}, store.ErrOrderNotFound
	}
	if carrier == "" {
		carrier = defaultCarrier
	}
	_, created, err := s.shipOrder(ctx, orderID, carrier, trackingCode, AllowedFrom(store.OrderStatusShipped, ActorSeller))
	if err != nil {
		if errors.Is(err, store.ErrStatusConflict) {
			msg := "order cannot be shipped in its current status"
			if cur, gerr := s.orderRepo.GetOrder(ctx, orderID); gerr == nil {
				msg = fmt.Sprintf("order in status %v cannot be shipped", cur.Status)
			}
			return store.Shipment{}, fmt.Errorf("%w: %s", ErrInvalidStatus, msg)
		}
		return store.Shipment{}, fmt.Errorf("create shipment: %w", err)
	}
	return created, nil
}

func (s *OrderService) shipOrder(ctx context.Context, orderID, carrier, trackingCode string, from []store.OrderStatus) (store.Order, store.Shipment, error) {
	now := time.Now()
	shipped, created, err := s.shipper.ShipOrder(ctx, orderID, from, store.Shipment{
		OrderID:      orderID,
		Carrier:      carrier,
		TrackingCode: strings.TrimSpace(trackingCode),
		Status:       store.ShipmentStatusPending,
		Checkpoints: []store.ShipmentCheckpoint{{
			Timestamp:   now,
			Location:    "Trung tâm phân loại & Bưu cục tiếp nhận",
			Description: strings.TrimSpace("Người bán đã bàn giao kiện hàng cho đơn vị vận chuyển " + carrier),
			CreatedAt:   now,
		}},
	})
	if err != nil {
		return store.Order{}, store.Shipment{}, err
	}
	s.logger.InfoContext(ctx, "created shipment tracking",
		"shipment_id", created.ID,
		"order_id", orderID,
		"carrier", carrier,
		"tracking_code", created.TrackingCode,
	)
	return shipped, created, nil
}

func (s *OrderService) GetShipmentTracking(ctx context.Context, trackingCode, orderID, shipmentID string) (store.Shipment, error) {
	if trackingCode != "" {
		return s.shipmentRepo.GetShipmentByTrackingCode(ctx, trackingCode)
	}
	if shipmentID != "" {
		return s.shipmentRepo.GetShipment(ctx, shipmentID)
	}
	if orderID != "" {
		return s.shipmentRepo.GetShipmentByOrderID(ctx, orderID)
	}
	return store.Shipment{}, errors.New("tracking_code, order_id, or shipment_id must be provided")
}

func (s *OrderService) AddShipmentCheckpoint(ctx context.Context, shipmentID, location, description string) (store.ShipmentCheckpoint, error) {
	cp := store.ShipmentCheckpoint{
		ShipmentID:  shipmentID,
		Timestamp:   time.Now(),
		Location:    location,
		Description: description,
		CreatedAt:   time.Now(),
	}
	return s.shipmentRepo.AddShipmentCheckpoint(ctx, cp)
}
