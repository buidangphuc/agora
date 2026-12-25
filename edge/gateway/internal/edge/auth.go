package edge

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
)

// AuthForwarder exposes the identity AuthService at the edge. Register, Login, RefreshSession,
// ConfirmEmail, RequestPasswordReset and ResetPassword are public — no Principal is required — so it forwards
// them straight to the identity service. Not retried (they are writes / credential-sensitive).
type AuthForwarder struct {
	identityv1connect.UnimplementedAuthServiceHandler
	client identityv1.AuthServiceClient
	edge   *Edge
}

func NewAuthForwarder(client identityv1.AuthServiceClient, edge *Edge) *AuthForwarder {
	return &AuthForwarder{client: client, edge: edge}
}

func (f *AuthForwarder) Register(
	ctx context.Context,
	req *connect.Request[identityv1.RegisterRequest],
) (*connect.Response[identityv1.RegisterResponse], error) {
	var out *identityv1.RegisterResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.Register(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) Login(
	ctx context.Context,
	req *connect.Request[identityv1.LoginRequest],
) (*connect.Response[identityv1.LoginResponse], error) {
	var out *identityv1.LoginResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.Login(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) RefreshSession(
	ctx context.Context,
	req *connect.Request[identityv1.RefreshSessionRequest],
) (*connect.Response[identityv1.RefreshSessionResponse], error) {
	var out *identityv1.RefreshSessionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RefreshSession(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) CreateHandoffCode(
	ctx context.Context,
	req *connect.Request[identityv1.CreateHandoffCodeRequest],
) (*connect.Response[identityv1.CreateHandoffCodeResponse], error) {
	if p, ok := principalFrom(ctx); !ok || p.ptype == "anonymous" || p.id == "" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *identityv1.CreateHandoffCodeResponse
	err := f.edge.callWrite(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateHandoffCode(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) ChangePassword(
	ctx context.Context,
	req *connect.Request[identityv1.ChangePasswordRequest],
) (*connect.Response[identityv1.ChangePasswordResponse], error) {
	if p, ok := principalFrom(ctx); !ok || p.ptype == "anonymous" || p.id == "" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *identityv1.ChangePasswordResponse
	err := f.edge.callWrite(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ChangePassword(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) PeekHandoffCode(
	ctx context.Context,
	req *connect.Request[identityv1.PeekHandoffCodeRequest],
) (*connect.Response[identityv1.PeekHandoffCodeResponse], error) {
	var out *identityv1.PeekHandoffCodeResponse
	err := f.edge.callRead(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.PeekHandoffCode(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) RedeemHandoffCode(
	ctx context.Context,
	req *connect.Request[identityv1.RedeemHandoffCodeRequest],
) (*connect.Response[identityv1.RedeemHandoffCodeResponse], error) {
	var out *identityv1.RedeemHandoffCodeResponse
	err := f.edge.callWrite(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RedeemHandoffCode(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) BecomeSeller(
	ctx context.Context,
	req *connect.Request[identityv1.BecomeSellerRequest],
) (*connect.Response[identityv1.BecomeSellerResponse], error) {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	if p.ptype != "user" {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("user principal required"))
	}
	var out *identityv1.BecomeSellerResponse
	err := f.edge.callWrite(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.BecomeSeller(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) GetMyAccount(
	ctx context.Context,
	req *connect.Request[identityv1.GetMyAccountRequest],
) (*connect.Response[identityv1.GetMyAccountResponse], error) {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *identityv1.GetMyAccountResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetMyAccount(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) SetMyEmail(
	ctx context.Context,
	req *connect.Request[identityv1.SetMyEmailRequest],
) (*connect.Response[identityv1.SetMyEmailResponse], error) {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *identityv1.SetMyEmailResponse
	err := f.edge.callWrite(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SetMyEmail(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) ResendEmailVerification(
	ctx context.Context,
	req *connect.Request[identityv1.ResendEmailVerificationRequest],
) (*connect.Response[identityv1.ResendEmailVerificationResponse], error) {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *identityv1.ResendEmailVerificationResponse
	err := f.edge.callWrite(f.edge.outgoingWithSID(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResendEmailVerification(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) UpdateMyProfile(
	ctx context.Context,
	req *connect.Request[identityv1.UpdateMyProfileRequest],
) (*connect.Response[identityv1.UpdateMyProfileResponse], error) {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *identityv1.UpdateMyProfileResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateMyProfile(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) ConfirmEmail(
	ctx context.Context,
	req *connect.Request[identityv1.ConfirmEmailRequest],
) (*connect.Response[identityv1.ConfirmEmailResponse], error) {
	var out *identityv1.ConfirmEmailResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ConfirmEmail(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) RequestPasswordReset(
	ctx context.Context,
	req *connect.Request[identityv1.RequestPasswordResetRequest],
) (*connect.Response[identityv1.RequestPasswordResetResponse], error) {
	var out *identityv1.RequestPasswordResetResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RequestPasswordReset(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AuthForwarder) ResetPassword(
	ctx context.Context,
	req *connect.Request[identityv1.ResetPasswordRequest],
) (*connect.Response[identityv1.ResetPasswordResponse], error) {
	var out *identityv1.ResetPasswordResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResetPassword(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
