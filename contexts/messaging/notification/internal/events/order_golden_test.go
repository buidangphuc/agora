package events_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheGoldenUndosOfOrderReachTheirReaders(t *testing.T) {
	type reader struct {
		user string
		code notificationv1.NotificationCode
	}
	buyer := func(code notificationv1.NotificationCode) reader { return reader{"buyer-1", code} }
	seller := func(code notificationv1.NotificationCode) reader { return reader{"seller-1", code} }
	want := map[string][]reader{
		"cancel_lost_none":         {buyer(codeEndedBuyer), seller(codeEndedSeller)},
		"cancel_lost_provider":     {buyer(codeEndedBuyer), seller(codeEndedSeller)},
		"cancel_none":              {buyer(codeBeforePayment)},
		"cancel_provider":          {seller(codeCancelSeller)},
		"cancel_returned_provider": {buyer(codeEndedBuyer), seller(codeEndedSeller)},
		"goodwill_cash":            {buyer(codeOwesBuyer)},
		"goodwill_provider":        {buyer(codeDecidedBuyer), seller(codeDecidedSeller)},
		"return_cash":              {buyer(codeOwesBuyer)},
		"return_provider":          {buyer(codeDecidedBuyer)},
		"ruled_cash":               {buyer(codeOwesRuledBuyer), seller(codeOwesRuledSeller)},
		"ruled_provider":           {buyer(codeRuledBuyer), seller(codeRuledSeller)},
	}

	const prefix = "../../../../ordering/order/internal/events/testdata/undo_decided_"
	files, err := filepath.Glob(prefix + "*.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".golden.json"))
	}
	if len(names) != len(want) || slices.ContainsFunc(names, func(n string) bool { return want[n] == nil }) {
		t.Fatalf("golden undos of order = %v, want the %d of the table", names, len(want))
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(prefix + name + ".golden.json")
			if err != nil {
				t.Fatal(err)
			}
			var golden struct{ Envelope, Payload json.RawMessage }
			if err := json.Unmarshal(raw, &golden); err != nil {
				t.Fatal(err)
			}
			envelope, undo := &eventsv1.EventEnvelope{}, &orderv1.UndoDecided{}
			if err := protojson.Unmarshal(golden.Envelope, envelope); err != nil {
				t.Fatal(err)
			}
			if err := protojson.Unmarshal(golden.Payload, undo); err != nil {
				t.Fatal(err)
			}
			if envelope.Payload, err = proto.Marshal(undo); err != nil {
				t.Fatal(err)
			}
			value, err := proto.Marshal(envelope)
			if err != nil {
				t.Fatal(err)
			}

			tx := &scriptedTx{}
			mustDeliver(t, events.NewOrderHandler(&scriptedPool{tx: tx}, nil), value)

			var got []reader
			for _, n := range tx.created {
				got = append(got, reader{n.GetUserId(), n.GetCode()})
			}
			if !slices.Equal(got, want[name]) {
				t.Errorf("told = %v, want %v", got, want[name])
			}
		})
	}
}

func TestTheGoldenDisputesOfOrderReachTheirReaders(t *testing.T) {
	const dir = "../../../../ordering/order/internal/events/testdata/"
	type reader struct {
		user string
		code notificationv1.NotificationCode
	}
	buyer := func(code notificationv1.NotificationCode) reader { return reader{"buyer-1", code} }
	seller := func(code notificationv1.NotificationCode) reader { return reader{"seller-1", code} }
	lost := []reader{buyer(codeNotUpheldBuyer), seller(codeNotUpheldSeller)}
	want := map[string][]reader{
		"return_changed_rejected":                   {buyer(codeRejected)},
		"return_changed_dispute_opened":             {seller(codeDisputeOpened)},
		"return_changed_dispute_closed":             lost,
		"undo_progressed_dispute_opened":            {seller(codeDisputeOpened)},
		"undo_progressed_dispute_closed":            lost,
		"undo_progressed_dispute_rejected_reported": lost,
		"undo_progressed_ruled":                     {buyer(codeOwesRuledBuyer), seller(codeOwesRuledSeller)},
	}

	var names []string
	for _, pattern := range []string{"return_changed_*", "undo_progressed_*"} {
		files, err := filepath.Glob(dir + pattern + ".golden.json")
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			names = append(names, strings.TrimSuffix(filepath.Base(file), ".golden.json"))
		}
	}
	if len(names) != len(want) || slices.ContainsFunc(names, func(n string) bool { return want[n] == nil }) {
		t.Fatalf("golden files of order = %v, want the %d of the table", names, len(want))
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(dir + name + ".golden.json")
			if err != nil {
				t.Fatal(err)
			}
			var golden struct{ Envelope, Payload json.RawMessage }
			if err := json.Unmarshal(raw, &golden); err != nil {
				t.Fatal(err)
			}
			var msg proto.Message = &orderv1.UndoProgressed{}
			if strings.HasPrefix(name, "return_changed_") {
				msg = &orderv1.ReturnChanged{}
			}
			envelope := &eventsv1.EventEnvelope{}
			if err := protojson.Unmarshal(golden.Envelope, envelope); err != nil {
				t.Fatal(err)
			}
			if err := protojson.Unmarshal(golden.Payload, msg); err != nil {
				t.Fatal(err)
			}
			if envelope.Payload, err = proto.Marshal(msg); err != nil {
				t.Fatal(err)
			}
			value, err := proto.Marshal(envelope)
			if err != nil {
				t.Fatal(err)
			}

			tx := &scriptedTx{}
			mustDeliver(t, events.NewOrderHandler(&scriptedPool{tx: tx}, nil), value)

			var got []reader
			for _, n := range tx.created {
				got = append(got, reader{n.GetUserId(), n.GetCode()})
			}
			if !slices.Equal(got, want[name]) {
				t.Errorf("told = %v, want %v", got, want[name])
			}
		})
	}
}
