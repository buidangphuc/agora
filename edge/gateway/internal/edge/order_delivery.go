package edge

import (
	"context"

	"connectrpc.com/connect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (f *OrderForwarder) GetDeliveryDetails(
	ctx context.Context,
	req *connect.Request[orderv1.GetDeliveryDetailsRequest],
) (*connect.Response[orderv1.GetDeliveryDetailsResponse], error) {
	var out *orderv1.GetDeliveryDetailsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetDeliveryDetails(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
