package events_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
)

func TestIgnoredAndBrokenRecordsOpenNoTransaction(t *testing.T) {
	broken := []byte("not a proto \xff\xff")
	for name, h := range map[string]struct {
		build   func(events.TxBeginner) consume.Handler
		own     []string
		foreign []string
	}{
		"listing": {
			func(p events.TxBeginner) consume.Handler { return events.NewListingHandler(p, defaultThreshold, nil) },
			[]string{listingChangedType, listingStockChangedType},
			[]string{chatMessageType, orderShippedType},
		},
		"chat": {
			func(p events.TxBeginner) consume.Handler { return events.NewChatHandler(p, nil, nil) },
			[]string{chatMessageType},
			[]string{listingChangedType, orderShippedType},
		},
		"order": {
			func(p events.TxBeginner) consume.Handler { return events.NewOrderHandler(p, nil) },
			[]string{orderShippedType, orderPlacedType, orderPaidType},
			[]string{listingChangedType, chatMessageType},
		},
		"parcel": {
			func(p events.TxBeginner) consume.Handler { return events.NewParcelHandler(p, nil) },
			[]string{parcelMovedType},
			[]string{orderShippedType},
		},
	} {
		settle := func(t *testing.T, raw []byte) error {
			t.Helper()
			pool := &scriptedPool{tx: readyTx()}
			err := deliver(h.build(pool), raw)
			if pool.begins != 0 {
				t.Errorf("transactions = %d, want none", pool.begins)
			}
			return err
		}
		for _, foreign := range append([]string{"platform.other.v1.X", ""}, h.foreign...) {
			t.Run(name+"/ignores type "+foreign, func(t *testing.T) {
				if err := settle(t, envelope(t, "evt-1", foreign, broken)); err != nil {
					t.Fatalf("error = %v, want none", err)
				}
			})
		}
		for _, own := range h.own {
			t.Run(name+"/refuses "+own+" without event id", func(t *testing.T) {
				requirePermanent(t, settle(t, envelope(t, "", own, nil)))
			})
		}
		t.Run(name+"/refuses a broken envelope", func(t *testing.T) {
			requirePermanent(t, settle(t, broken))
		})
	}
}
