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
	buyer := func(code notificationv1.NotificationCode) goldenReader {
		return goldenReader{user: "buyer-1", code: code}
	}
	seller := func(code notificationv1.NotificationCode) goldenReader {
		return goldenReader{user: "seller-1", code: code}
	}
	want := map[string][]goldenReader{
		"cancel_lost_none":         {buyer(codeEndedBuyer), seller(codeEndedSeller)},
		"cancel_lost_provider":     {buyer(codeEndedBuyer), seller(codeEndedSeller)},
		"cancel_none":              {buyer(codeBeforePayment)},
		"cancel_provider":          {seller(codeCancelSeller)},
		"cancel_returned_provider": {buyer(codeEndedBuyer), seller(codeEndedSeller)},
		"goodwill_cash":            {buyer(codeOwesBuyer)},
		"goodwill_provider":        {buyer(codeDecidedBuyer), seller(codeDecidedSeller)},
		"return_cash":              {buyer(codeOwesBuyer)},
		"return_provider":          {buyer(codeDecidedBuyer)},
		"ruled_cash":               {buyer(codeOwesRuledBuyer), {user: "seller-1", code: codeOwesRuledSeller, units: 2}},
		"ruled_provider":           {buyer(codeRuledBuyer), {user: "seller-1", code: codeRuledSeller, units: 2}},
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
			got := deliverGolden(t, prefix+name+".golden.json", &orderv1.UndoDecided{}, nil)
			for i := range got {
				got[i].amount = 0
				if !strings.HasPrefix(name, "ruled_") {
					got[i].units = 0
				}
			}
			if !slices.Equal(got, want[name]) {
				t.Errorf("told = %v, want %v", got, want[name])
			}
		})
	}
}

type goldenReader struct {
	user          string
	code          notificationv1.NotificationCode
	amount, units int64
}

func deliverGolden[M proto.Message](t *testing.T, file string, payload M, change func(M)) []goldenReader {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var golden struct{ Envelope, Payload json.RawMessage }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	envelope := &eventsv1.EventEnvelope{}
	if err := protojson.Unmarshal(golden.Envelope, envelope); err != nil {
		t.Fatal(err)
	}
	if err := protojson.Unmarshal(golden.Payload, payload); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(payload)
	}
	if envelope.Payload, err = proto.Marshal(payload); err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}

	tx := &scriptedTx{}
	mustDeliver(t, events.NewOrderHandler(&scriptedPool{tx: tx}, nil), value)

	var got []goldenReader
	for _, n := range tx.created {
		p := n.GetParams()
		got = append(got, goldenReader{n.GetUserId(), n.GetCode(), p.GetAmount(), int64(p.GetUnits())})
	}
	return got
}

func TestTheGoldenClaimsOfOrderReachTheirReaders(t *testing.T) {
	const (
		dir    = "../../../../ordering/order/internal/events/testdata/"
		suffix = ".golden.json"
		amount = 120000
	)
	buyer := func(code notificationv1.NotificationCode) goldenReader {
		return goldenReader{user: "buyer-1", code: code, amount: amount}
	}
	seller := func(code notificationv1.NotificationCode) goldenReader {
		return goldenReader{user: "seller-1", code: code, amount: amount, units: 2}
	}
	want := map[string][]goldenReader{
		"return_changed_pending":       {seller(notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REQUESTED_SELLER)},
		"return_changed_approved":      {buyer(notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_SCHEDULED_BUYER)},
		"undo_decided_return_cash":     {buyer(codeOwesBuyer), seller(notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_CASH_SELLER)},
		"undo_decided_return_provider": {buyer(codeDecidedBuyer), seller(codeDecidedSeller)},
	}

	var names []string
	for _, pattern := range []string{"return_changed_pending*", "return_changed_approved*", "undo_decided_return_*"} {
		files, err := filepath.Glob(dir + pattern + suffix)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			names = append(names, strings.TrimSuffix(strings.TrimPrefix(file, dir), suffix))
		}
	}
	if len(names) != len(want) || slices.ContainsFunc(names, func(n string) bool { return want[n] == nil }) {
		t.Fatalf("golden claims of order = %v, want the %d of the table", names, len(want))
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			var got []goldenReader
			if strings.HasPrefix(name, "return_changed_") {
				got = deliverGolden(t, dir+name+suffix, &orderv1.ReturnChanged{}, nil)
			} else {
				got = deliverGolden(t, dir+name+suffix, &orderv1.UndoDecided{}, func(e *orderv1.UndoDecided) {
					e.ActorIsSeller = false
				})
			}
			if !slices.Equal(got, want[name]) {
				t.Errorf("told = %+v, want %+v", got, want[name])
			}
		})
	}
}

func TestTheGoldenDisputesOfOrderReachTheirReaders(t *testing.T) {
	const dir = "../../../../ordering/order/internal/events/testdata/"
	buyer := func(code notificationv1.NotificationCode) goldenReader {
		return goldenReader{user: "buyer-1", code: code}
	}
	seller := func(code notificationv1.NotificationCode) goldenReader {
		return goldenReader{user: "seller-1", code: code}
	}
	lost := []goldenReader{buyer(codeNotUpheldBuyer), seller(codeNotUpheldSeller)}
	want := map[string][]goldenReader{
		"return_changed_pending":                    {seller(notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REQUESTED_SELLER)},
		"return_changed_approved":                   {buyer(notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_SCHEDULED_BUYER)},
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
			var msg proto.Message = &orderv1.UndoProgressed{}
			if strings.HasPrefix(name, "return_changed_") {
				msg = &orderv1.ReturnChanged{}
			}
			got := deliverGolden(t, dir+name+".golden.json", msg, nil)
			for i := range got {
				got[i].amount, got[i].units = 0, 0
			}
			if !slices.Equal(got, want[name]) {
				t.Errorf("told = %v, want %v", got, want[name])
			}
		})
	}
}
