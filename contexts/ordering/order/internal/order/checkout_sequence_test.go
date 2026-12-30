package order_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type callFault struct {
	mode string
	from int
}

type callTape struct {
	failAt int
	mode   string
	faults map[string]callFault
	calls  []string
	cancel context.CancelFunc
}

func (t *callTape) plannedFault(name string) (string, bool) {
	f, ok := t.faults[name]
	if !ok {
		return "", false
	}
	seen := 0
	for _, line := range t.calls {
		if verb, _, _ := strings.Cut(line, " "); verb == name {
			seen++
		}
	}
	return f.mode, seen >= f.from
}

func taped[R any](ctx context.Context, t *callTape, name, arg string, do func() (R, error)) (R, error) {
	line := strings.TrimSpace(name + " " + arg)
	if err := ctx.Err(); err != nil {
		line += " ctx=" + err.Error()
	}
	t.calls = append(t.calls, line)
	mode, planned := t.plannedFault(name)
	if !planned {
		if len(t.calls) != t.failAt {
			return do()
		}
		mode = t.mode
	}
	var zero R
	switch mode {
	case "before":
		return zero, status.Error(codes.Unavailable, "boom")
	case "after":
		_, _ = do()
		return zero, status.Error(codes.Unavailable, "boom")
	case "refuse":
		return zero, status.Error(codes.FailedPrecondition, "boom")
	case "cancel":
		t.cancel()
		return zero, context.Canceled
	case "panic":
		panic("boom")
	}
	return do()
}

func tapedErr(ctx context.Context, t *callTape, name, arg string, do func() error) error {
	_, err := taped(ctx, t, name, arg, func() (struct{}, error) { return struct{}{}, do() })
	return err
}

type tapedCart struct {
	*fakeCartRepo
	t *callTape
}

func (c tapedCart) GetCart(ctx context.Context, buyer string) ([]store.CartItem, error) {
	return taped(ctx, c.t, "cart.get", "", func() ([]store.CartItem, error) { return c.fakeCartRepo.GetCart(ctx, buyer) })
}

func (c tapedCart) UpdateItemPrice(ctx context.Context, buyer, id string, price int64) error {
	return tapedErr(ctx, c.t, "cart.reprice", fmt.Sprint(id, " ", price), func() error { return c.fakeCartRepo.UpdateItemPrice(ctx, buyer, id, price) })
}

func (c tapedCart) RemoveItems(ctx context.Context, buyer string, ids []string) error {
	return tapedErr(ctx, c.t, "cart.remove", fmt.Sprint(ids), func() error { return c.fakeCartRepo.RemoveItems(ctx, buyer, ids) })
}

type tapedDomain struct {
	upstream.DomainClient
	t *callTape
}

func (d tapedDomain) GetListing(ctx context.Context, in *listingv1.GetListingRequest, o ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	return taped(ctx, d.t, "listing.get", in.GetId(), func() (*listingv1.GetListingResponse, error) { return d.DomainClient.GetListing(ctx, in, o...) })
}

func (d tapedDomain) ReserveStock(ctx context.Context, in *listingv1.ReserveStockRequest, o ...grpc.CallOption) (*listingv1.ReserveStockResponse, error) {
	return taped(ctx, d.t, "stock.reserve", in.GetListingId()+" "+in.GetReservationId(), func() (*listingv1.ReserveStockResponse, error) { return d.DomainClient.ReserveStock(ctx, in, o...) })
}

func (d tapedDomain) CommitReservation(ctx context.Context, in *listingv1.CommitReservationRequest, o ...grpc.CallOption) (*listingv1.CommitReservationResponse, error) {
	return taped(ctx, d.t, "stock.commit", in.GetReservationId(), func() (*listingv1.CommitReservationResponse, error) {
		return d.DomainClient.CommitReservation(ctx, in, o...)
	})
}

func (d tapedDomain) ReleaseStock(ctx context.Context, in *listingv1.ReleaseStockRequest, o ...grpc.CallOption) (*listingv1.ReleaseStockResponse, error) {
	return taped(ctx, d.t, "stock.release", in.GetReservationId(), func() (*listingv1.ReleaseStockResponse, error) { return d.DomainClient.ReleaseStock(ctx, in, o...) })
}

type tapedPromo struct {
	order.PromotionClient
	t *callTape
}

func (p tapedPromo) ValidateAndReserve(ctx context.Context, in *promotionv1.ValidateAndReserveRequest, o ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	arg := fmt.Sprint(in.GetCode(), " ", in.GetReservationId(), " ", in.GetCartSubtotal(), " ", in.GetSellerId())
	return taped(ctx, p.t, "voucher.reserve", arg, func() (*promotionv1.ValidateAndReserveResponse, error) {
		return p.PromotionClient.ValidateAndReserve(ctx, in, o...)
	})
}

func (p tapedPromo) BindReservation(ctx context.Context, in *promotionv1.BindReservationRequest, o ...grpc.CallOption) (*promotionv1.BindReservationResponse, error) {
	return taped(ctx, p.t, "voucher.bind", in.GetReservationId()+" "+in.GetOrderId(), func() (*promotionv1.BindReservationResponse, error) {
		return p.PromotionClient.BindReservation(ctx, in, o...)
	})
}

func (p tapedPromo) ReleaseReservation(ctx context.Context, in *promotionv1.ReleaseReservationRequest, o ...grpc.CallOption) (*promotionv1.ReleaseReservationResponse, error) {
	return taped(ctx, p.t, "voucher.release", in.GetReservationId(), func() (*promotionv1.ReleaseReservationResponse, error) {
		return p.PromotionClient.ReleaseReservation(ctx, in, o...)
	})
}

type tapedFlash struct {
	order.OrderFlashClient
	t *callTape
}

func (f tapedFlash) GetActiveFlashSale(ctx context.Context, in *promotionv1.GetActiveFlashSaleRequest, o ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error) {
	return taped(ctx, f.t, "flash.get", in.GetListingId(), func() (*promotionv1.GetActiveFlashSaleResponse, error) {
		return f.OrderFlashClient.GetActiveFlashSale(ctx, in, o...)
	})
}

func (f tapedFlash) ReserveFlashSaleStock(ctx context.Context, in *promotionv1.ReserveFlashSaleStockRequest, o ...grpc.CallOption) (*promotionv1.ReserveFlashSaleStockResponse, error) {
	return taped(ctx, f.t, "flash.reserve", in.GetReservationId(), func() (*promotionv1.ReserveFlashSaleStockResponse, error) {
		return f.OrderFlashClient.ReserveFlashSaleStock(ctx, in, o...)
	})
}

func (f tapedFlash) CommitFlashSaleStock(ctx context.Context, in *promotionv1.CommitFlashSaleStockRequest, o ...grpc.CallOption) (*promotionv1.CommitFlashSaleStockResponse, error) {
	return taped(ctx, f.t, "flash.commit", in.GetReservationId(), func() (*promotionv1.CommitFlashSaleStockResponse, error) {
		return f.OrderFlashClient.CommitFlashSaleStock(ctx, in, o...)
	})
}

func (f tapedFlash) ReleaseFlashSaleStock(ctx context.Context, in *promotionv1.ReleaseFlashSaleStockRequest, o ...grpc.CallOption) (*promotionv1.ReleaseFlashSaleStockResponse, error) {
	return taped(ctx, f.t, "flash.release", in.GetReservationId(), func() (*promotionv1.ReleaseFlashSaleStockResponse, error) {
		return f.OrderFlashClient.ReleaseFlashSaleStock(ctx, in, o...)
	})
}

type tapedSagas struct {
	*recordingSagaRepo
	t *callTape
}

func (r tapedSagas) CreateSaga(ctx context.Context, in store.Saga) (store.Saga, bool, error) {
	created := false
	sg, err := taped(ctx, r.t, "saga.create", in.IdempotencyKey, func() (store.Saga, error) {
		got, ok, err := r.recordingSagaRepo.CreateSaga(ctx, in)
		created = ok
		return got, err
	})
	return sg, created && err == nil, err
}

func (r tapedSagas) UpdateSagaStatus(ctx context.Context, id string, st store.SagaStatus) error {
	return tapedErr(ctx, r.t, "saga.status", fmt.Sprint(id, " ", st), func() error { return r.recordingSagaRepo.UpdateSagaStatus(ctx, id, st) })
}

func (r tapedSagas) CreateReservation(ctx context.Context, in store.Reservation) (store.Reservation, error) {
	return taped(ctx, r.t, "reservation.create", in.ID, func() (store.Reservation, error) { return r.recordingSagaRepo.CreateReservation(ctx, in) })
}

func (r tapedSagas) UpdateReservationStatus(ctx context.Context, id string, st store.ReservationStatus) error {
	return tapedErr(ctx, r.t, "reservation.status", fmt.Sprint(id, " ", st), func() error { return r.recordingSagaRepo.UpdateReservationStatus(ctx, id, st) })
}

func (r tapedSagas) ListReservationsBySaga(ctx context.Context, id string) ([]store.Reservation, error) {
	return taped(ctx, r.t, "reservation.list", id, func() ([]store.Reservation, error) {
		out, err := r.recordingSagaRepo.ListReservationsBySaga(ctx, id)
		slices.SortFunc(out, func(a, b store.Reservation) int { return strings.Compare(a.ListingID, b.ListingID) })
		return out, err
	})
}

func (r tapedSagas) RecordVoucherHolds(ctx context.Context, id string, holds []string) error {
	return tapedErr(ctx, r.t, "saga.recordVouchers", fmt.Sprint(id, " ", holds), func() error { return r.recordingSagaRepo.RecordVoucherHolds(ctx, id, holds) })
}

func (r tapedSagas) ClearVoucherHold(ctx context.Context, id, hold string) error {
	return tapedErr(ctx, r.t, "saga.clearVoucher", hold, func() error { return r.recordingSagaRepo.ClearVoucherHold(ctx, id, hold) })
}

func (r tapedSagas) RecordFlashHolds(ctx context.Context, id string, holds []string) error {
	return tapedErr(ctx, r.t, "saga.recordFlash", fmt.Sprint(id, " ", holds), func() error { return r.recordingSagaRepo.RecordFlashHolds(ctx, id, holds) })
}

func (r tapedSagas) ClearFlashHold(ctx context.Context, id, hold string) error {
	return tapedErr(ctx, r.t, "saga.clearFlash", hold, func() error { return r.recordingSagaRepo.ClearFlashHold(ctx, id, hold) })
}

type tapedOrders struct {
	*fake.InMemoryOrderRepository
	t *callTape
}

func (r tapedOrders) GetOrder(ctx context.Context, id string) (store.Order, error) {
	return taped(ctx, r.t, "order.get", id, func() (store.Order, error) { return r.InMemoryOrderRepository.GetOrder(ctx, id) })
}

type tapedPlacer struct {
	store.OrderPlacer
	t       *callTape
	orders  *fake.InMemoryOrderRepository
	outcome string
}

func (p tapedPlacer) PlaceOrders(ctx context.Context, id string, placed []store.PlacedOrder) ([]store.Order, error) {
	var arg strings.Builder
	arg.WriteString(id)
	for _, po := range placed {
		o := po.Order
		fmt.Fprintf(&arg, " [%s %s->%s status=%d total=%d sub=%d ship=%d pm=%d cur=%s province=%d/%s voucher=%s disc=%d platform=%s/%d checkout=%s deadline=%s reservations=%v items=",
			o.ID, o.SellerID, o.BuyerID, o.Status, o.TotalAmount, o.ItemsSubtotal, o.ShippingFee, o.PaymentMethod, o.Currency, o.ShippingAddress.Province, o.ShippingAddress.WardCode,
			o.VoucherCode, o.DiscountAmount, o.PlatformVoucherCode, o.PlatformDiscountAmount, o.CheckoutID, po.PaymentDeadline, po.ReservationIDs)
		for _, it := range o.Items {
			fmt.Fprintf(&arg, "%dx%s@%d", it.Quantity, it.ListingID, it.UnitPrice)
		}
		arg.WriteString("]")
	}
	return taped(ctx, p.t, "orders.place", arg.String(), func() ([]store.Order, error) {
		switch p.outcome {
		case "lost":
			return nil, fmt.Errorf("x: %w", store.ErrReservationLost)
		case "partial":
			_, _ = p.orders.CreateOrder(ctx, placed[0].Order)
			return nil, errors.New("commit ack lost")
		}
		return p.OrderPlacer.PlaceOrders(ctx, id, placed)
	})
}

type tapedAddresses struct {
	identityv1.AddressServiceClient
	t *callTape
}

func (a tapedAddresses) ListAddresses(ctx context.Context, in *identityv1.ListAddressesRequest, o ...grpc.CallOption) (*identityv1.ListAddressesResponse, error) {
	return taped(ctx, a.t, "address.list", "", func() (*identityv1.ListAddressesResponse, error) {
		return a.AddressServiceClient.ListAddresses(ctx, in, o...)
	})
}

type sequenceCase struct {
	name      string
	placement string
	preview   bool
	modes     []string
	opts      []order.CheckoutOption
	method    int32
	voucher   string
	itemIDs   []string
	buyer     string
	salePrice int64
	logs      io.Writer
}

type sequenceRun struct {
	calls  []string
	result string
}

var tapeUUID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

func (c sequenceCase) run(t *testing.T, mode string, failAt int) sequenceRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tp := &callTape{failAt: failAt, mode: mode, cancel: cancel}
	orders := fake.NewInMemoryOrderRepository()
	sagas := fake.NewInMemorySagaRepository()
	recorded := &recordingSagaRepo{SagaRepository: sagas}
	domain := &pricedDomain{
		Domain: upstreamtest.NewDomain(map[string]int32{"lst_a": 10, "lst_b": 5}),
		listings: map[string]*listingv1.Listing{
			"lst_a": {Id: "lst_a", Price: 1500, SellerId: "sa", Stock: 10, ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI},
			"lst_b": {Id: "lst_b", Price: 2000, SellerId: "sb", Stock: 5, ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI},
		},
	}
	sale := c.salePrice
	if sale == 0 {
		sale = 1000
	}
	flash := &holdFake{sales: map[string]*promotionv1.GetActiveFlashSaleResponse{"lst_a": activeSale("", sale)}}
	cart := &fakeCartRepo{items: []store.CartItem{
		{ID: "ci_b", ListingID: "lst_b", Quantity: 1, SellerID: "sb", UnitPrice: 2000, Title: "B"},
		{ID: "ci_a", ListingID: "lst_a", Quantity: 2, SellerID: "sa", UnitPrice: 1000, Title: "A"},
	}}
	promo := newMsPromo(msCatalog())
	logs := c.logs
	if logs == nil {
		logs = io.Discard
	}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	svc := newSvc(t, tapedOrders{orders, tp}, tapedCart{cart, tp}, nil, nil, tapedDomain{domain, tp},
		tapedAddresses{&pvAddr{addrs: []*identityv1.Address{pvHome()}}, tp}, logger,
		order.WithSagaRepository(tapedSagas{recorded, tp}),
		order.WithOrderPlacer(tapedPlacer{fake.NewInMemoryOrderPlacer(orders, sagas), tp, orders, c.placement}),
		order.WithPromotionClient(tapedPromo{promo, tp}),
		order.WithOrderFlashSaleClient(tapedFlash{flash, tp}),
		order.WithPaymentDeadline(24*time.Hour),
		order.WithReleaseRetry(0, 1, 1))
	buyer := c.buyer
	if buyer == "" {
		buyer = "buyer_1"
	}

	result := ""
	func() {
		defer func() {
			if p := recover(); p != nil {
				result = fmt.Sprint("panic=", p)
			}
		}()
		if c.preview {
			got, err := svc.PreviewCheckout(ctx, buyer, "", c.itemIDs, c.opts...)
			result = fmt.Sprintf("groups=%d total=%d discount=%d err=%v", len(got.GetGroups()), got.GetTotalAmount(), got.GetDiscountAmount(), err)
			return
		}
		got, err := svc.CreateOrdersFromCart(ctx, buyer, addr(), c.itemIDs, c.method, c.voucher, c.opts...)
		result = fmt.Sprintf("orders=%d err=%v", len(got), err)
	}()
	stored, err := orders.ListBuyerOrders(context.Background(), buyer, 0)
	if err != nil {
		t.Fatal(err)
	}
	saga := "none"
	if id := recorded.lastSagaID(); id != "" {
		sg, err := sagas.GetSaga(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		saga = fmt.Sprintf("%d vouchers=%v flash=%v", sg.Status, sg.VoucherHolds, sg.FlashHolds)
	}
	result += fmt.Sprintf(" | stored=%d saga=%s heldVouchers=%d", len(stored), saga, len(promo.heldIDs()))

	ids := map[string]string{}
	name := func(s string) string {
		return tapeUUID.ReplaceAllStringFunc(s, func(u string) string {
			if ids[u] == "" {
				ids[u] = fmt.Sprintf("U%d", len(ids)+1)
			}
			return ids[u]
		})
	}
	for i := range tp.calls {
		tp.calls[i] = name(tp.calls[i])
	}
	return sequenceRun{calls: tp.calls, result: name(result)}
}

func TestCheckoutCallSequence(t *testing.T) {
	everyMode := []string{"before", "after", "refuse", "cancel", "panic"}
	slots := order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, "PLAT")
	refused := order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}, {SellerId: "sb", Code: "NOPE"}, {SellerId: "zz", Code: "NOPE2"}}, "NOPE3")
	cases := []sequenceCase{
		{name: "vouchers and flash", opts: []order.CheckoutOption{slots}, method: 2, modes: everyMode},
		{name: "vouchers and flash, reservation lost at placement", placement: "lost", opts: []order.CheckoutOption{slots}, method: 2},
		{name: "vouchers and flash, partial placement", placement: "partial", opts: []order.CheckoutOption{slots}, method: 2},
		{name: "no voucher", modes: []string{"before"}},
		{name: "voucher code", voucher: "PLAT", modes: []string{"before"}},
		{name: "voucher code of a shop", voucher: "SHOPA"},
		{name: "refused vouchers", opts: []order.CheckoutOption{refused}, modes: []string{"before"}},
		{name: "keyed", opts: []order.CheckoutOption{order.WithIdempotencyKey("key-1")}, modes: []string{"before", "cancel"}},
		{name: "keyed, nothing selected", opts: []order.CheckoutOption{order.WithIdempotencyKey("key-1")}, itemIDs: []string{"gone"}},
		{name: "keyed, own listing", opts: []order.CheckoutOption{order.WithIdempotencyKey("key-1")}, buyer: "sa"},
		{name: "keyed, price changed", opts: []order.CheckoutOption{order.WithIdempotencyKey("key-1")}, salePrice: 900},
		{name: "nothing selected", itemIDs: []string{"gone"}},
		{name: "own listing", buyer: "sa"},
		{name: "price changed", salePrice: 900},
		{name: "preview", preview: true, opts: []order.CheckoutOption{slots}, modes: []string{"before", "cancel"}},
		{name: "preview, nothing selected", preview: true, itemIDs: []string{"gone"}},
		{name: "preview, own listing", preview: true, buyer: "sa"},
		{name: "preview, price changed", preview: true, salePrice: 900},
	}

	var got strings.Builder
	for _, c := range cases {
		clean := c.run(t, "", 0)
		fmt.Fprintf(&got, "== %s\n%s\n=> %s\n", c.name, strings.Join(clean.calls, "\n"), clean.result)
		for _, mode := range c.modes {
			for i := 1; i <= len(clean.calls); i++ {
				r := c.run(t, mode, i)
				if !slices.Equal(r.calls[:i], clean.calls[:i]) {
					t.Fatalf("%s, %s at call %d: the calls before the failure differ from a clean run", c.name, mode, i)
				}
				verb, _, _ := strings.Cut(r.calls[i-1], " ")
				fmt.Fprintf(&got, "-- %s at %d %s\n", mode, i, verb)
				for _, line := range r.calls[i:] {
					fmt.Fprintf(&got, "   %s\n", line)
				}
				fmt.Fprintf(&got, "=> %s\n", r.result)
			}
		}
	}

	golden := filepath.Join("testdata", "checkout_sequence.golden")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(golden), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
	heading := ""
	for i := range max(len(gotLines), len(wantLines)) {
		g, w := "<end>", "<end>"
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if strings.HasPrefix(w, "== ") || strings.HasPrefix(w, "-- ") {
			heading = w
		}
		if g != w {
			t.Fatalf("checkout call sequence changed at %s:%d (%s)\n got: %s\nwant: %s", golden, i+1, heading, g, w)
		}
	}
}

func TestCheckoutFailureLogsSagaAndStep(t *testing.T) {
	steps := map[string]string{
		"reservation.create":  "reserve_groups",
		"stock.reserve":       "reserve_groups",
		"flash.reserve":       "reserve_groups",
		"reservation.status":  "place_orders",
		"voucher.reserve":     "resolve_vouchers",
		"saga.recordFlash":    "record_flash_holds",
		"flash.commit":        "commit_flash",
		"stock.commit":        "commit_stock",
		"saga.recordVouchers": "record_voucher_holds",
		"voucher.bind":        "bind_vouchers",
		"orders.place":        "place_orders",
	}
	var logs bytes.Buffer
	c := sequenceCase{
		opts: []order.CheckoutOption{order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, "PLAT")},
		logs: &logs,
	}
	failedSteps := func(mode string, at int) (sequenceRun, []string) {
		logs.Reset()
		r := c.run(t, mode, at)
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
			if !strings.Contains(line, "checkout step failed") {
				continue
			}
			var rec struct {
				SagaID string `json:"saga_id"`
				Step   string `json:"step"`
			}
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				t.Fatal(err)
			}
			if !tapeUUID.MatchString(rec.SagaID) {
				t.Errorf("no saga id in %s", line)
			}
			if strings.Contains(line, "buyer_1") {
				t.Errorf("raw buyer id in %s", line)
			}
			out = append(out, rec.Step)
		}
		return r, out
	}

	clean, failed := failedSteps("", 0)
	if len(failed) != 0 {
		t.Fatalf("a clean checkout logged failed steps %v", failed)
	}
	for i, call := range clean.calls {
		verb, _, _ := strings.Cut(call, " ")
		var want []string
		if step := steps[verb]; step != "" {
			want = []string{step}
		}
		if _, got := failedSteps("refuse", i+1); !slices.Equal(got, want) {
			t.Errorf("failure at call %d %s: logged steps %v, want %v", i+1, verb, got, want)
		}
	}
	c.placement = "partial"
	if _, got := failedSteps("", 0); !slices.Equal(got, []string{"place_orders"}) {
		t.Errorf("partial placement: logged steps %v, want place_orders", got)
	}
}
