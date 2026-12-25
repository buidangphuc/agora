package rpc

import (
	"context"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type AddressHandler struct {
	identityv1.UnimplementedAddressServiceServer

	repo   store.AddressRepository
	logger *slog.Logger
}

func NewAddressHandler(repo store.AddressRepository, logger *slog.Logger) *AddressHandler {
	return &AddressHandler{repo: repo, logger: orDefault(logger)}
}

func (h *AddressHandler) ListAddresses(ctx context.Context, _ *identityv1.ListAddressesRequest) (*identityv1.ListAddressesResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.repo.List(ctx, p.ID)
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	wire := make([]*identityv1.Address, 0, len(items))
	for _, a := range items {
		wire = append(wire, toWireAddress(a))
	}
	return &identityv1.ListAddressesResponse{Addresses: wire}, nil
}

func (h *AddressHandler) CreateAddress(ctx context.Context, req *identityv1.CreateAddressRequest) (*identityv1.CreateAddressResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkAddress(req); err != nil {
		return nil, err
	}
	created, err := h.repo.Create(ctx, store.Address{
		UserID:        p.ID,
		RecipientName: req.GetRecipientName(),
		Phone:         req.GetPhone(),
		Street:        req.GetStreet(),
		Province:      int32(req.GetProvince()),
		WardCode:      req.GetWardCode(),
		IsDefault:     req.GetIsDefault(),
	})
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.CreateAddressResponse{Address: toWireAddress(created)}, nil
}

func (h *AddressHandler) UpdateAddress(ctx context.Context, req *identityv1.UpdateAddressRequest) (*identityv1.UpdateAddressResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "address id is required")
	}
	if err := checkAddress(req); err != nil {
		return nil, err
	}
	updated, err := h.repo.Update(ctx, store.Address{
		ID:            req.GetId(),
		UserID:        p.ID,
		RecipientName: req.GetRecipientName(),
		Phone:         req.GetPhone(),
		Street:        req.GetStreet(),
		Province:      int32(req.GetProvince()),
		WardCode:      req.GetWardCode(),
		IsDefault:     req.GetIsDefault(),
	})
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.UpdateAddressResponse{Address: toWireAddress(updated)}, nil
}

func (h *AddressHandler) DeleteAddress(ctx context.Context, req *identityv1.DeleteAddressRequest) (*identityv1.DeleteAddressResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "address id is required")
	}
	if err := h.repo.Delete(ctx, req.GetId(), p.ID); err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.DeleteAddressResponse{}, nil
}

func (h *AddressHandler) SetDefaultAddress(ctx context.Context, req *identityv1.SetDefaultAddressRequest) (*identityv1.SetDefaultAddressResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "address id is required")
	}
	updated, err := h.repo.SetDefault(ctx, req.GetId(), p.ID)
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	return &identityv1.SetDefaultAddressResponse{Address: toWireAddress(updated)}, nil
}

type addressInput interface {
	GetRecipientName() string
	GetPhone() string
	GetStreet() string
	GetProvince() identityv1.Province
	GetWardCode() string
}

func checkAddress(in addressInput) error {
	switch {
	case in.GetRecipientName() == "" || in.GetPhone() == "" || in.GetStreet() == "":
		return status.Error(codes.InvalidArgument, "recipient_name, phone and street are required")
	case !adminunits.HasProvince(in.GetProvince()):
		return status.Error(codes.InvalidArgument, "province is unknown")
	case !adminunits.HasWard(in.GetProvince(), in.GetWardCode()):
		return status.Error(codes.InvalidArgument, "ward_code is not a ward of the province")
	}
	return nil
}

func toWireAddress(a store.Address) *identityv1.Address {
	province := identityv1.Province(a.Province)
	return &identityv1.Address{
		Id:            a.ID,
		UserId:        a.UserID,
		RecipientName: a.RecipientName,
		Phone:         a.Phone,
		Street:        a.Street,
		Province:      province,
		WardCode:      a.WardCode,
		ProvinceName:  adminunits.ProvinceName(province),
		WardName:      adminunits.WardName(province, a.WardCode),
		IsDefault:     a.IsDefault,
	}
}
