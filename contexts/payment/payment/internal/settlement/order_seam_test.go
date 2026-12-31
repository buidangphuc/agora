package settlement_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type decidedSeries struct {
	OrderID string `json:"order_id"`
	Sale    struct {
		Goods           int64 `json:"goods"`
		ShopDiscount    int64 `json:"shop_discount"`
		ShippingFee     int64 `json:"shipping_fee"`
		PlatformVoucher int64 `json:"platform_voucher"`
		Xu              int64 `json:"xu"`
		Money           int64 `json:"money"`
		PaidOnline      bool  `json:"paid_online"`
	} `json:"sale"`
	Undos []json.RawMessage `json:"undos"`
}

func TestNoDecisionOfOrderIsRefused(t *testing.T) {
	path := "../../../../../contracts/testdata/undo-series.json"
	if other := os.Getenv("UNDO_SERIES_FILE"); other != "" {
		path = other
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var all []decidedSeries
	if err := json.Unmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no series")
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, s := range all {
		undos := make([]*orderv1.UndoDecided, len(s.Undos))
		for i, body := range s.Undos {
			undos[i] = &orderv1.UndoDecided{}
			if err := protojson.Unmarshal(body, undos[i]); err != nil {
				t.Fatalf("%s: %v", s.OrderID, err)
			}
		}
		shuffled := slices.Clone(undos)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		for _, order := range [][]*orderv1.UndoDecided{undos, shuffled} {
			for at := range len(order) + 1 {
				bookDecided(t, s, order, at)
			}
		}
		if t.Failed() {
			return
		}
	}
}

func bookDecided(t *testing.T, s decidedSeries, undos []*orderv1.UndoDecided, at int) {
	t.Helper()
	r := newUndoRig(t)
	sale, seller := s.Sale, undos[0].GetSellerId()
	unpaid := undos[0].GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_NONE
	var tx store.PaymentTransaction
	var credit []rec
	switch {
	case sale.PaidOnline:
		tx = r.paidWithXu(s.OrderID, sale.Money, sale.Xu)
		credit = []rec{paidBreakdownRecord(t, s.OrderID, sale.Money, breakdown{
			items: amt(sale.Goods), shipping: amt(sale.ShippingFee), shop: amt(sale.ShopDiscount), platform: amt(sale.PlatformVoucher),
		}, seller)}
	case !unpaid:
		credit = []rec{{Key: s.OrderID, Value: envelope(t, settlement.OrderCompletedEventType, "completed-"+s.OrderID, &orderv1.OrderCompleted{
			OrderId: s.OrderID, BuyerId: "buyer", SellerId: seller, TotalAmount: sale.Money, XuAmount: sale.Xu,
			PlatformDiscountAmount: sale.PlatformVoucher, Currency: "VND", CompletedAt: timestamppb.Now(),
		})}}
	}
	var undone int64
	for i := 0; i <= len(undos); i++ {
		if i == at {
			r.handle(credit...)
		}
		if i < len(undos) {
			r.handle(messageRecord(t, undos[i]))
			undone += undos[i].GetValue()
		}
	}
	what := fmt.Sprintf("%s with the credit at %d", s.OrderID, at)
	answers := r.answers()
	if len(answers) < len(undos) {
		t.Fatalf("%s: %d answers for %d undos", what, len(answers), len(undos))
	}
	for _, a := range answers {
		if a.state != booking {
			t.Errorf("%s: %+v", what, a)
		}
	}
	if sale.PaidOnline && undone == sale.Money+sale.Xu {
		if got := r.status(t, tx.ID); got.Status != store.PaymentStatusRefunded {
			t.Errorf("%s: payment %+v, want REFUNDED", what, got)
		}
	}
}
