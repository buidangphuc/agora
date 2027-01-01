package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestInMemoryShipmentRepository(t *testing.T) {
	ctx := context.Background()
	repo := fake.NewInMemoryShipmentRepository()

	// 1. Create Shipment
	s := store.Shipment{
		OrderID:      "order-abc",
		Carrier:      "Chuồn Chuồn",
		TrackingCode: "TRACK-VN-123456",
		Checkpoints: []store.ShipmentCheckpoint{
			{
				Timestamp:   time.Now(),
				Location:    "Kho Hub Tân Bình, TP.HCM",
				Description: "Đã tiếp nhận kiện hàng từ người bán",
			},
		},
	}

	created, err := repo.CreateShipment(ctx, s)
	if err != nil {
		t.Fatalf("CreateShipment failed: %v", err)
	}
	if created.ID == "" {
		t.Errorf("expected generated shipment ID")
	}
	if created.Status != store.ShipmentStatusPending {
		t.Errorf("expected status PENDING, got %d", created.Status)
	}
	if len(created.Checkpoints) != 1 {
		t.Errorf("expected 1 checkpoint, got %d", len(created.Checkpoints))
	}

	// 2. Get Shipment by ID
	got, err := repo.GetShipment(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetShipment failed: %v", err)
	}
	if got.TrackingCode != "TRACK-VN-123456" {
		t.Errorf("expected tracking code TRACK-VN-123456, got %s", got.TrackingCode)
	}
	if len(got.Checkpoints) != 1 {
		t.Errorf("expected 1 checkpoint loaded, got %d", len(got.Checkpoints))
	}

	// 3. Get Shipment by Tracking Code
	byTracking, err := repo.GetShipmentByTrackingCode(ctx, "TRACK-VN-123456")
	if err != nil {
		t.Fatalf("GetShipmentByTrackingCode failed: %v", err)
	}
	if byTracking.ID != created.ID {
		t.Errorf("expected ID %s, got %s", created.ID, byTracking.ID)
	}

	// 4. Get Shipment by Order ID
	byOrder, err := repo.GetShipmentByOrderID(ctx, "order-abc")
	if err != nil {
		t.Fatalf("GetShipmentByOrderID failed: %v", err)
	}
	if byOrder.ID != created.ID {
		t.Errorf("expected ID %s, got %s", created.ID, byOrder.ID)
	}

	// 5. Add Checkpoint
	newCp := store.ShipmentCheckpoint{
		ShipmentID:  created.ID,
		Timestamp:   time.Now(),
		Location:    "Kho Trung Chuyển Củ Chi",
		Description: "Kiện hàng đang trung chuyển đến bưu cục phát",
	}
	addedCp, err := repo.AddShipmentCheckpoint(ctx, newCp)
	if err != nil {
		t.Fatalf("AddShipmentCheckpoint failed: %v", err)
	}
	if addedCp.ID == "" {
		t.Errorf("expected generated checkpoint ID")
	}

	// Verify loaded checkpoints
	updatedShipment, err := repo.GetShipment(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetShipment after checkpoint add failed: %v", err)
	}
	if len(updatedShipment.Checkpoints) != 2 {
		t.Errorf("expected 2 checkpoints, got %d", len(updatedShipment.Checkpoints))
	}

	// 6. Update Status
	updated, err := repo.UpdateShipmentStatus(ctx, created.ID, store.ShipmentStatusInTransit)
	if err != nil {
		t.Fatalf("UpdateShipmentStatus failed: %v", err)
	}
	if updated.Status != store.ShipmentStatusInTransit {
		t.Errorf("expected status IN_TRANSIT, got %d", updated.Status)
	}

	// 7. Not Found checks
	if _, err := repo.GetShipment(ctx, "non-existent"); !errors.Is(err, store.ErrShipmentNotFound) {
		t.Errorf("expected ErrShipmentNotFound, got %v", err)
	}
	if _, err := repo.GetShipmentByTrackingCode(ctx, "non-existent"); !errors.Is(err, store.ErrShipmentNotFound) {
		t.Errorf("expected ErrShipmentNotFound, got %v", err)
	}
	if _, err := repo.GetShipmentByOrderID(ctx, "non-existent"); !errors.Is(err, store.ErrShipmentNotFound) {
		t.Errorf("expected ErrShipmentNotFound, got %v", err)
	}
}
