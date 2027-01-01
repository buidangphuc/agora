package events_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func TestAParcelTellsNoErasedPerson(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	var logs bytes.Buffer
	h := events.NewParcelHandler(pool, slog.New(slog.NewTextHandler(&logs, nil)))
	if _, err := store.NewEraser(pool).Erase(context.Background(), "gone-buyer"); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("gone-buyer"))
	hash := hex.EncodeToString(sum[:])
	returning := logisticsv1.ParcelState_PARCEL_STATE_RETURNING

	before := moved(returning)
	before.BuyerId = "gone-buyer"
	send(t, h, "e-before", parcelMovedType, before)
	ageAndPurge(t, owner, pool)
	after := moved(returning)
	after.BuyerId = hash
	send(t, h, "e-after", parcelMovedType, after)

	wantCodes(t, pool, "gone-buyer")
	wantCodes(t, pool, hash)
	seller := notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_SELLER
	wantCodes(t, pool, "S1", seller, seller)
	if out := logs.String(); strings.Contains(out, "gone-buyer") || strings.Contains(out, hash) {
		t.Errorf("logs name the erased person: %q", out)
	}
}
