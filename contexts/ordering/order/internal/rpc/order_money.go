package rpc

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const (
	orderMoneyPage   = 500
	orderMoneyMaxIDs = 200
)

type MoneyBooks interface {
	ListOrderMoney(ctx context.Context, from, to time.Time, after store.OrderMoneyCursor, limit int) ([]store.OrderMoney, error)
	OrderMoneyByIDs(ctx context.Context, ids []string) ([]store.OrderMoney, error)
}

// WithMoneyBooks makes ListOrderMoney answer; without it the call is UNIMPLEMENTED.
func (h *OrderHandler) WithMoneyBooks(b MoneyBooks) *OrderHandler {
	h.money = b
	return h
}

func (h *OrderHandler) ListOrderMoney(ctx context.Context, req *orderv1.ListOrderMoneyRequest) (*orderv1.ListOrderMoneyResponse, error) {
	if _, err := auth.RequireService(ctx, "order.internal.read"); err != nil {
		return nil, err
	}
	if h.money == nil {
		return nil, status.Error(codes.Unimplemented, "order money is not configured")
	}
	window := req.GetUpdatedFrom() != nil || req.GetUpdatedTo() != nil || req.GetCursor() != ""
	if ids := req.GetOrderIds(); len(ids) > 0 {
		if window || len(ids) > orderMoneyMaxIDs {
			return nil, status.Error(codes.InvalidArgument, "order_ids takes at most 200 ids and no period")
		}
		orders, err := h.money.OrderMoneyByIDs(ctx, ids)
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		return &orderv1.ListOrderMoneyResponse{Orders: orderMoneyToProto(orders)}, nil
	}
	if req.GetUpdatedFrom() == nil || req.GetUpdatedTo() == nil || !req.GetUpdatedTo().AsTime().After(req.GetUpdatedFrom().AsTime()) {
		return nil, status.Error(codes.InvalidArgument, "updated_from must be before updated_to")
	}
	after, err := parseMoneyCursor(req.GetCursor())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "unknown cursor")
	}
	orders, err := h.money.ListOrderMoney(ctx, req.GetUpdatedFrom().AsTime(), req.GetUpdatedTo().AsTime(), after, orderMoneyPage)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	resp := &orderv1.ListOrderMoneyResponse{Orders: orderMoneyToProto(orders)}
	if len(orders) == orderMoneyPage {
		resp.NextCursor = formatMoneyCursor(orders[len(orders)-1].Cursor())
	}
	return resp, nil
}

func formatMoneyCursor(c store.OrderMoneyCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.UpdatedAt.UnixMicro(), 10) + "|" + c.ID))
}

func parseMoneyCursor(raw string) (store.OrderMoneyCursor, error) {
	if raw == "" {
		return store.OrderMoneyCursor{}, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return store.OrderMoneyCursor{}, err
	}
	micros, id, ok := strings.Cut(string(b), "|")
	at, err := strconv.ParseInt(micros, 10, 64)
	if !ok || err != nil || id == "" {
		return store.OrderMoneyCursor{}, errors.New("malformed cursor")
	}
	return store.OrderMoneyCursor{UpdatedAt: time.UnixMicro(at), ID: id}, nil
}

func orderMoneyToProto(orders []store.OrderMoney) []*orderv1.OrderMoney {
	out := make([]*orderv1.OrderMoney, len(orders))
	for i, m := range orders {
		out[i] = &orderv1.OrderMoney{
			OrderId: m.OrderID, Status: orderv1.OrderStatus(m.Status), PaymentMethod: paymentv1.PaymentMethod(m.PaymentMethod),
			TotalAmount: m.TotalAmount, XuAmount: m.XuAmount, SellerId: m.SellerID, ItemsSubtotal: m.ItemsSubtotal,
			ShopDiscountAmount: m.ShopDiscount, PlatformDiscountAmount: m.PlatformDiscount,
			PaidOnline: m.PaidOnline,
		}
		if m.ReturnsClosedAt != nil {
			out[i].ReturnsClosedAt = timestamppb.New(*m.ReturnsClosedAt)
		}
		for _, u := range m.Undos {
			out[i].Undos = append(out[i].Undos, &orderv1.UndoMoney{
				UndoId: u.ID, Seq: u.Seq, Kind: u.Kind, Channel: u.Channel, BorneBy: u.BorneBy, BeforeValue: u.Before,
				GoodsValue: u.Goods, ShippingValue: u.Shipping, Money: u.Money, Xu: u.Xu, PlatformVoucher: u.Voucher,
				PlatformVoucherGoods: u.VoucherGoods, AllGoodsUndone: u.AllGoodsUndone, BookingState: u.BookingState,
				AnswerVersion: u.AnswerVersion, MoneyState: u.MoneyState, DecidedAt: timestamppb.New(u.DecidedAt),
			})
		}
		for _, ret := range m.RefundedReturns {
			out[i].RefundedReturns = append(out[i].RefundedReturns, &orderv1.RefundedReturn{ReturnId: ret.ID, UndoId: ret.UndoID, RefundAmount: ret.Amount})
		}
		for _, ret := range m.ValuedReturns {
			out[i].ValuedReturns = append(out[i].ValuedReturns, &orderv1.ValuedReturn{ReturnId: ret.ID, XuAmount: ret.Xu, PlatformDiscountAmount: ret.Voucher})
		}
	}
	return out
}
