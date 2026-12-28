package edge

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1/verificationv1connect"
)

// VerificationForwarder forwards KYC submit/status/review calls to the verification service.
type VerificationForwarder struct {
	verificationv1connect.UnimplementedVerificationServiceHandler
	client verificationv1.VerificationServiceClient
	edge   *Edge
}

func NewVerificationForwarder(client verificationv1.VerificationServiceClient, edge *Edge) *VerificationForwarder {
	return &VerificationForwarder{client: client, edge: edge}
}

func (f *VerificationForwarder) SubmitKyc(
	ctx context.Context,
	req *connect.Request[verificationv1.SubmitKycRequest],
) (*connect.Response[verificationv1.SubmitKycResponse], error) {
	var out *verificationv1.SubmitKycResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SubmitKyc(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VerificationForwarder) GetVerificationStatus(
	ctx context.Context,
	req *connect.Request[verificationv1.GetVerificationStatusRequest],
) (*connect.Response[verificationv1.GetVerificationStatusResponse], error) {
	var out *verificationv1.GetVerificationStatusResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetVerificationStatus(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VerificationForwarder) ReviewKyc(
	ctx context.Context,
	req *connect.Request[verificationv1.ReviewKycRequest],
) (*connect.Response[verificationv1.ReviewKycResponse], error) {
	var out *verificationv1.ReviewKycResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ReviewKyc(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VerificationForwarder) CreateKycUploadUrl( //nolint:revive // bound to generated interface
	ctx context.Context,
	req *connect.Request[verificationv1.CreateKycUploadUrlRequest],
) (*connect.Response[verificationv1.CreateKycUploadUrlResponse], error) {
	if err := requireUser(ctx); err != nil {
		return nil, err
	}
	var out *verificationv1.CreateKycUploadUrlResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateKycUploadUrl(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VerificationForwarder) ListKycSubmissions(
	ctx context.Context,
	req *connect.Request[verificationv1.ListKycSubmissionsRequest],
) (*connect.Response[verificationv1.ListKycSubmissionsResponse], error) {
	var out *verificationv1.ListKycSubmissionsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListKycSubmissions(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VerificationForwarder) GetKycDocumentUrl( //nolint:revive // bound to generated interface
	ctx context.Context,
	req *connect.Request[verificationv1.GetKycDocumentUrlRequest],
) (*connect.Response[verificationv1.GetKycDocumentUrlResponse], error) {
	var out *verificationv1.GetKycDocumentUrlResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetKycDocumentUrl(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VerificationForwarder) GetPublicBadges(
	ctx context.Context,
	req *connect.Request[verificationv1.GetPublicBadgesRequest],
) (*connect.Response[verificationv1.GetPublicBadgesResponse], error) {
	var out *verificationv1.GetPublicBadgesResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetPublicBadges(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func requireUser(ctx context.Context) error {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	return nil
}
