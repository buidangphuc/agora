package store_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/audit"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/store"
)

func TestAnAuditEventIsReadBackAsItWasWritten(t *testing.T) {
	repo := store.NewPostgres(migratedPool(t))
	ctx := context.Background()
	for name, metadata := range map[string]map[string]string{
		"decision-1": {"ruling": "BUYER_FAVOUR", "resolution": `Hoàn tiền: "hàng giả" & <hỏng>`, "order_id": "order-1", "empty": ""},
		"decision-2": nil,
	} {
		written := audit.Event{
			ActorID: "admin-of-" + name, Action: "dispute.resolve", TargetType: "dispute", TargetID: name, Metadata: metadata,
		}
		appended, err := repo.Append(ctx, written)
		if err != nil {
			t.Fatal(err)
		}
		got, total, err := repo.Query(ctx, audit.Filter{TargetID: name})
		if err != nil || total != 1 || len(got) != 1 {
			t.Fatalf("%s: %d events of %d err %v, want 1 of 1", name, len(got), total, err)
		}
		if appended.ID == "" || got[0].ID != appended.ID || got[0].CreatedAt.IsZero() || !got[0].CreatedAt.Equal(appended.CreatedAt) {
			t.Errorf("%s: stored id %q at %v, want %q at %v", name, got[0].ID, got[0].CreatedAt, appended.ID, appended.CreatedAt)
		}
		want := written
		if want.Metadata == nil {
			want.Metadata = map[string]string{}
		}
		read := got[0]
		read.ID, read.CreatedAt = "", time.Time{}
		if !reflect.DeepEqual(read, want) {
			t.Errorf("%s: read %+v, want %+v", name, read, want)
		}
	}
}
