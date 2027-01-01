package upstream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	servicePrincipalID    = "service-engagement"
	servicePrincipalScope = "order.read"
)

var ErrOrderNotFound = errors.New("order not found")

var ErrOrderClientNotConfigured = errors.New("order client not configured")

var ErrOrderIDRequired = errors.New("order id required")

type OrderClient struct {
	conn *grpc.ClientConn
	svc  orderv1.OrderServiceClient
}

func NewOrderClient(addr string) (*OrderClient, error) {
	conn, err := sdkupstream.NewClient(addr, sdkupstream.AsService(servicePrincipalID, servicePrincipalScope))
	if err != nil {
		return nil, fmt.Errorf("dial order at %s: %w", addr, err)
	}
	return &OrderClient{conn: conn, svc: orderv1.NewOrderServiceClient(conn)}, nil
}

func (c *OrderClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *OrderClient) VerifyPurchase(ctx context.Context, buyerID, listingID, orderID string) (bool, string, error) {
	if c == nil || c.svc == nil {
		return false, "", ErrOrderClientNotConfigured
	}
	if orderID == "" {
		return false, "", ErrOrderIDRequired
	}
	resp, err := c.svc.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return false, "", nil
		}
		return false, "", fmt.Errorf("get order %s: %w", orderID, err)
	}
	order := resp.GetOrder()
	if order == nil {
		return false, "", nil
	}
	if order.GetBuyerId() != buyerID {
		return false, "", nil
	}
	if order.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_COMPLETED {
		return false, order.GetSellerId(), nil
	}
	for _, item := range order.GetItems() {
		if item.GetListingId() == listingID {
			return true, order.GetSellerId(), nil
		}
	}
	return false, order.GetSellerId(), nil
}

func (c *OrderClient) GetOrderParties(ctx context.Context, orderID string) (buyerID, sellerID string, err error) {
	if c == nil || c.svc == nil {
		return "", "", errors.New("order client not configured")
	}
	if orderID == "" {
		return "", "", ErrOrderNotFound
	}
	resp, err := c.svc.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return "", "", ErrOrderNotFound
		}
		slog.ErrorContext(ctx, "get order parties: cannot read order from the order service",
			"order_id", orderID, "grpc_code", status.Code(err).String(), "err", err)
		return "", "", fmt.Errorf("get order %s: %w", orderID, err)
	}
	order := resp.GetOrder()
	if order == nil {
		return "", "", ErrOrderNotFound
	}
	return order.GetBuyerId(), order.GetSellerId(), nil
}

var ErrReturnNotFound = errors.New("return not found")
