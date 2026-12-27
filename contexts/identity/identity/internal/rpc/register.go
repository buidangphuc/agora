package rpc

import (
	"context"

	"google.golang.org/grpc"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type Handlers struct {
	Auth    *AuthHandler
	Address *AddressHandler
	Session *SessionHandler
	Profile *ProfileHandler
	Admin   *AccountAdminHandler
	Privacy *PrivacyHandler
	Consent *ConsentLookupHandler
	Mail    *AccountMailHandler
	Staff   *StaffHandler
}

func Register(srv *grpc.Server, h Handlers) {
	g := forcedChangeGuard(h.Auth)
	if h.Auth != nil {
		srv.RegisterService(g(&identityv1.AuthService_ServiceDesc), h.Auth)
	}
	if h.Address != nil {
		srv.RegisterService(g(&identityv1.AddressService_ServiceDesc), h.Address)
	}
	if h.Session != nil {
		srv.RegisterService(g(&identityv1.SessionService_ServiceDesc), h.Session)
	}
	if h.Profile != nil {
		srv.RegisterService(g(&identityv1.PublicProfileService_ServiceDesc), h.Profile)
	}
	if h.Admin != nil {
		srv.RegisterService(g(&identityv1.AccountAdminService_ServiceDesc), h.Admin)
	}
	if h.Staff != nil {
		srv.RegisterService(g(&identityv1.StaffService_ServiceDesc), h.Staff)
	}
	if h.Privacy != nil {
		srv.RegisterService(g(&identityv1.PrivacyService_ServiceDesc), h.Privacy)
	}
	if h.Consent != nil {
		srv.RegisterService(g(&identityv1.ConsentLookupService_ServiceDesc), h.Consent)
	}
	if h.Mail != nil {
		srv.RegisterService(g(&identityv1.AccountMailService_ServiceDesc), h.Mail)
	}
}

const changePasswordMethod = "/platform.identity.v1.AuthService/ChangePassword"

func forcedChangeGuard(a *AuthHandler) func(*grpc.ServiceDesc) *grpc.ServiceDesc {
	return func(desc *grpc.ServiceDesc) *grpc.ServiceDesc {
		if a == nil {
			return desc
		}
		out := *desc
		out.Methods = make([]grpc.MethodDesc, len(desc.Methods))
		for i, m := range desc.Methods {
			orig := m.Handler
			m.Handler = func(srv any, ctx context.Context, dec func(any) error, ic grpc.UnaryServerInterceptor) (any, error) {
				if ic == nil {
					return orig(srv, ctx, dec, nil)
				}
				return orig(srv, ctx, dec, func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
					return ic(ctx, req, info, func(ctx context.Context, req any) (any, error) {
						if err := a.denyForcedChange(ctx, info.FullMethod); err != nil {
							return nil, err
						}
						return next(ctx, req)
					})
				})
			}
			out.Methods[i] = m
		}
		return &out
	}
}
