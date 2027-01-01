package events_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	seriesFile   = "../../../../../contracts/testdata/undo-series.json"
	seriesPerRun = 100
	seriesMin    = 5
)

type seriesSale struct {
	Goods           int64 `json:"goods"`
	ShopDiscount    int64 `json:"shop_discount"`
	ShippingFee     int64 `json:"shipping_fee"`
	PlatformVoucher int64 `json:"platform_voucher"`
	Xu              int64 `json:"xu"`
	Money           int64 `json:"money"`
	PaidOnline      bool  `json:"paid_online"`
}

type series struct {
	OrderID string
	Sale    seriesSale
	Undos   []*orderv1.UndoDecided
}

type seriesJSON struct {
	OrderID string            `json:"order_id"`
	Sale    seriesSale        `json:"sale"`
	Undos   []json.RawMessage `json:"undos"`
}

const (
	kindMixed        = "paid online"
	kindVoucherGoods = "vouchers paid all goods"
	kindVoucherAll   = "vouchers paid everything"
	kindXuOnly       = "xu only"
	kindCashBare     = "cash without xu and voucher"
	kindCashShares   = "cash with xu and voucher"
	kindUnpaidCancel = "unpaid cancel"
	kindClaimCut     = "a claim cut by a goodwill refund"
	kindEndedTwice   = "cancelled after it was fully undone"
)

var seriesKinds = []string{
	kindMixed, kindVoucherGoods, kindVoucherAll, kindXuOnly, kindCashBare, kindCashShares, kindUnpaidCancel, kindClaimCut, kindEndedTwice,
}

func kindsOf(s series) []string {
	sale := s.Sale
	var kinds []string
	add := func(is bool, kind string) {
		if is {
			kinds = append(kinds, kind)
		}
	}
	value := sale.Money + sale.Xu
	add(sale.PaidOnline, kindMixed)
	add(value > 0 && sale.PlatformVoucher > 0 && sale.PlatformVoucher >= sale.Goods-sale.ShopDiscount, kindVoucherGoods)
	add(value == 0 && sale.PlatformVoucher > 0, kindVoucherAll)
	add(sale.Xu > 0 && sale.Money == 0 && sale.PlatformVoucher == 0, kindXuOnly)
	add(!sale.PaidOnline && sale.Xu == 0 && sale.PlatformVoucher == 0, kindCashBare)
	add(!sale.PaidOnline && sale.Xu > 0 && sale.PlatformVoucher > 0, kindCashShares)
	var cancelled, goodwill, byAgora, cut, endedTwice bool
	for _, u := range s.Undos {
		switch u.Kind {
		case orderv1.UndoKind_UNDO_KIND_CANCEL:
			cancelled = true
			endedTwice = endedTwice || byAgora && u.Value == 0 && u.BeforeValue > 0
		case orderv1.UndoKind_UNDO_KIND_GOODWILL:
			goodwill = true
			byAgora = byAgora || u.BorneBy == orderv1.UndoBearer_UNDO_BEARER_AGORA
		case orderv1.UndoKind_UNDO_KIND_RETURN:
			cut = cut || goodwill && u.Value < u.AskedValue
		}
	}
	add(!sale.PaidOnline && cancelled, kindUnpaidCancel)
	add(cut, kindClaimCut)
	add(endedTwice, kindEndedTwice)
	return kinds
}

type seriesRun struct {
	t      *testing.T
	rng    *rand.Rand
	order  store.Order
	paidAt time.Time
	before store.Before
	undos  []*orderv1.UndoDecided
}

func (r *seriesRun) upTo(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return r.rng.Int64N(n + 1)
}

func (r *seriesRun) some(n int64) int64 { return 1 + r.rng.Int64N(n) }

func (r *seriesRun) goodsLeft() int64 { return r.order.GoodsPaid - r.order.UndoneGoods }

func (r *seriesRun) shippingLeft() int64 { return r.order.ShippingPaid - r.order.UndoneShipping }

func (r *seriesRun) decide(ask store.UndoAsk) {
	r.t.Helper()
	if ask.Goodwill == nil && ask.Return != nil && ask.Award == nil {
		ask.Award = &store.ClaimAward{Goods: ask.Return.GoodsAmount, Shipping: ask.Return.ShippingAmount}
	}
	d, err := store.PlanUndo(r.order, ask, r.before)
	if err != nil {
		r.t.Fatalf("%s: %v", r.order.ID, err)
	}
	d.Undo.Seq = int32(len(r.undos) + 1)
	d.Undo.DecidedAt = r.paidAt.Add(time.Duration(d.Undo.Seq) * 24 * time.Hour)
	if ask.Goodwill != nil && d.Undo.DisputeFrom != nil {
		from := d.Undo.DecidedAt.Add(store.ApprovedCashGrace)
		d.Undo.DisputeFrom = &from
	}
	d.Order.Items = nil
	row, _, err := events.BuildUndoDecidedOutboxRow(d)
	if err != nil {
		r.t.Fatal(err)
	}
	var envelope eventsv1.EventEnvelope
	event := &orderv1.UndoDecided{}
	if err := proto.Unmarshal(row.Payload, &envelope); err != nil {
		r.t.Fatal(err)
	}
	if err := proto.Unmarshal(envelope.Payload, event); err != nil {
		r.t.Fatal(err)
	}
	r.undos = append(r.undos, event)
	r.order.UndoneGoods += d.Undo.Goods
	r.order.UndoneShipping += d.Undo.Shipping
	r.before.GoodsClosed = r.before.GoodsClosed || d.Undo.AllGoodsUndone
}

func (r *seriesRun) claim(amount int64, reason orderv1.ReturnReason) *store.OrderReturn {
	ret := &store.OrderReturn{
		ID: fmt.Sprintf("%s-return-%d", r.order.ID, len(r.undos)+1), OrderID: r.order.ID,
		RefundAmount: amount, ReasonCode: reason, StatusChangedAt: r.paidAt,
	}
	ret.GoodsAmount = min(amount, r.goodsLeft())
	ret.ShippingAmount = amount - ret.GoodsAmount
	return ret
}

func (r *seriesRun) refund(goods, shipping int64) {
	g := &store.Goodwill{RefundID: fmt.Sprintf("%s-refund-%d", r.order.ID, len(r.undos)+1), Goods: goods, Shipping: shipping}
	if r.rng.IntN(3) == 0 {
		g.BorneBy = orderv1.UndoBearer_UNDO_BEARER_AGORA
	}
	r.goodwill(g)
}

func (r *seriesRun) goodwill(g *store.Goodwill) {
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_STAFF, Goodwill: g}
	if r.order.PaidAt == nil {
		claim := g.Claim(r.order)
		claim.ID, claim.StatusChangedAt = fmt.Sprintf("%s-return-%d", r.order.ID, len(r.undos)+1), r.paidAt
		ask.Return = &claim
	}
	r.decide(ask)
}

func (r *seriesRun) cancel() {
	r.order.CancelReason = int32(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND)
	r.decide(store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER})
}

func (r *seriesRun) steps() {
	reasons := []orderv1.ReturnReason{
		orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND,
		orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED,
	}
	for range r.rng.IntN(4) {
		left := r.goodsLeft() + r.shippingLeft()
		if left == 0 {
			return
		}
		if r.rng.IntN(2) == 0 {
			amount := r.some(left)
			r.decide(store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: r.claim(amount, reasons[r.rng.IntN(len(reasons))])})
			continue
		}
		goods, shipping := r.upTo(r.goodsLeft()), r.upTo(r.shippingLeft())
		if goods+shipping > 0 {
			r.refund(goods, shipping)
		}
	}
	switch left := r.goodsLeft() + r.shippingLeft(); {
	case r.order.PaidAt != nil && r.rng.IntN(2) == 0:
		r.cancel()
	case left > 0:
		ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: r.claim(left, orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM)}
		if r.order.GoodsPaid == 0 {
			ask.Award = &store.ClaimAward{ShippingDue: true, Lines: []store.AwardLine{{ItemID: "i1", Quantity: 1, CountsAsUndone: true}}}
		}
		r.decide(ask)
	case len(r.undos) == 0:
		r.cancel()
	}
}

func (r *seriesRun) cutClaim() {
	claim := r.claim(r.goodsLeft()+r.shippingLeft(), orderv1.ReturnReason_RETURN_REASON_DEFECTIVE)
	r.refund(r.some(r.goodsLeft()-1), 0)
	claim.GoodsAmount = min(claim.RefundAmount, r.goodsLeft())
	claim.ShippingAmount = claim.RefundAmount - claim.GoodsAmount
	r.decide(store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: claim})
}

func (r *seriesRun) endedTwice() {
	r.goodwill(&store.Goodwill{RefundID: r.order.ID + "-refund-1", Goods: r.some(r.goodsLeft() - 1), BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA})
	r.decide(store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: r.claim(r.goodsLeft()+r.shippingLeft(), orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM)})
	r.cancel()
}

func decidedSeries(t *testing.T, n int) []series {
	t.Helper()
	out := make([]series, 0, n)
	for i := range n {
		kind := seriesKinds[i%len(seriesKinds)]
		r := &seriesRun{
			t: t, rng: rand.New(rand.NewPCG(20261231, uint64(i))),
			paidAt: time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC),
		}
		sale := seriesSale{Goods: 1000 + r.upTo(900000), PaidOnline: true}
		sale.ShopDiscount = r.upTo(sale.Goods / 5)
		sale.ShippingFee = r.upTo(50000)
		goodsDue := sale.Goods - sale.ShopDiscount
		due := goodsDue + sale.ShippingFee
		sale.PlatformVoucher = r.upTo(goodsDue / 4)
		sale.Xu = r.upTo((due - sale.PlatformVoucher) / 3)
		switch kind {
		case kindVoucherGoods:
			sale.ShippingFee = 1000 + r.upTo(50000)
			due = goodsDue + sale.ShippingFee
			sale.PlatformVoucher = goodsDue + r.upTo(sale.ShippingFee-1)
			sale.Xu = r.upTo(due - sale.PlatformVoucher - 1)
		case kindVoucherAll:
			sale.PlatformVoucher, sale.Xu = due, 0
		case kindXuOnly:
			sale.PlatformVoucher, sale.Xu = 0, due
		case kindCashBare:
			sale.PlatformVoucher, sale.Xu, sale.PaidOnline = 0, 0, false
		case kindCashShares:
			sale.PlatformVoucher, sale.PaidOnline = r.some(goodsDue/4), false
			sale.Xu = r.some((due - sale.PlatformVoucher) / 3)
		case kindUnpaidCancel:
			sale.PaidOnline = false
		}
		sale.Money = due - sale.PlatformVoucher - sale.Xu
		r.order = store.Order{
			ID: fmt.Sprintf("series-order-%03d", i+1), BuyerID: "buyer-1", SellerID: "seller-1", Currency: "VND",
			ItemsSubtotal: sale.Goods, ShippingFee: sale.ShippingFee, DiscountAmount: sale.ShopDiscount + sale.PlatformVoucher,
			PlatformDiscountAmount: sale.PlatformVoucher, TotalAmount: sale.Money, XuAmount: sale.Xu,
		}
		if sale.PaidOnline {
			r.order.PaidAt = &r.paidAt
		}
		r.order.FillPaid()
		r.order.Items = []store.OrderItem{{ID: "i1", Quantity: 1, GoodsValue: r.order.GoodsPaid}}
		switch kind {
		case kindVoucherAll, kindUnpaidCancel:
			r.cancel()
		case kindClaimCut:
			r.cutClaim()
		case kindEndedTwice:
			r.endedTwice()
		default:
			r.steps()
		}
		out = append(out, series{OrderID: r.order.ID, Sale: sale, Undos: r.undos})
	}
	return out
}

func readSeries(path string) ([]series, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file []seriesJSON
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make([]series, len(file))
	for i, s := range file {
		out[i] = series{OrderID: s.OrderID, Sale: s.Sale}
		for _, body := range s.Undos {
			u := &orderv1.UndoDecided{}
			if err := protojson.Unmarshal(body, u); err != nil {
				return nil, fmt.Errorf("%s: series %s: %w", path, s.OrderID, err)
			}
			out[i].Undos = append(out[i].Undos, u)
		}
	}
	return out, nil
}

func writeSeries(path string, all []series) error {
	var out bytes.Buffer
	out.WriteString("[\n")
	for i, s := range all {
		line := seriesJSON{OrderID: s.OrderID, Sale: s.Sale}
		for _, u := range s.Undos {
			body, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(u)
			if err != nil {
				return err
			}
			line.Undos = append(line.Undos, body)
		}
		raw, err := json.Marshal(line)
		if err != nil {
			return err
		}
		if i > 0 {
			out.WriteString(",\n")
		}
		out.Write(raw)
	}
	out.WriteString("\n]\n")
	return os.WriteFile(path, out.Bytes(), 0o600)
}

func checkSeries(file, decided []series) error {
	var faults []string
	if len(file) != len(decided) {
		faults = append(faults, fmt.Sprintf("%d series, order decides %d", len(file), len(decided)))
	}
	for i := range min(len(file), len(decided)) {
		got, want := file[i], decided[i]
		same := got.OrderID == want.OrderID && got.Sale == want.Sale && len(got.Undos) == len(want.Undos)
		for j := 0; same && j < len(got.Undos); j++ {
			same = proto.Equal(got.Undos[j], want.Undos[j])
		}
		if !same {
			faults = append(faults, "series "+want.OrderID+" is not what order decides")
		}
	}
	count := map[string]int{}
	for _, s := range file {
		for _, kind := range kindsOf(s) {
			count[kind]++
		}
	}
	for _, kind := range seriesKinds {
		if count[kind] < seriesMin {
			faults = append(faults, fmt.Sprintf("%d series of %q, want %d", count[kind], kind, seriesMin))
		}
	}
	if len(faults) > 0 {
		return errors.New(strings.Join(faults, "; "))
	}
	return nil
}

func TestTheSeriesAreWhatOrderDecides(t *testing.T) {
	path, n := seriesFile, seriesPerRun
	if other := os.Getenv("UNDO_SERIES_FILE"); other != "" {
		path = other
	}
	if count := os.Getenv("UNDO_SERIES"); count != "" {
		var err error
		if n, err = strconv.Atoi(count); err != nil {
			t.Fatalf("UNDO_SERIES: %v", err)
		}
	}
	decided := decidedSeries(t, n)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := writeSeries(path, decided); err != nil {
			t.Fatal(err)
		}
	}
	file, err := readSeries(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSeries(file, decided); err != nil {
		t.Fatal(err)
	}
}

func TestASeriesThatOrderDidNotDecideIsRefused(t *testing.T) {
	decided := decidedSeries(t, seriesPerRun)
	if err := checkSeries(decided, decided); err != nil {
		t.Fatal(err)
	}

	changed := decidedSeries(t, seriesPerRun)
	changed[0].Undos[0].Money++
	if err := checkSeries(changed, decided); err == nil || !strings.Contains(err.Error(), changed[0].OrderID) {
		t.Errorf("a changed amount gives %v, want the series %s", err, changed[0].OrderID)
	}

	var thin []series
	kept := 0
	for _, s := range decided {
		if kinds := kindsOf(s); strings.Contains(strings.Join(kinds, ","), kindClaimCut) {
			if kept++; kept >= seriesMin {
				continue
			}
		}
		thin = append(thin, s)
	}
	if err := checkSeries(thin, thin); err == nil || !strings.Contains(err.Error(), kindClaimCut) {
		t.Errorf("%d claims that were cut give %v, want the kind", seriesMin-1, err)
	}
}
