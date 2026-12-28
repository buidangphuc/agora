package edge

import (
	"context"

	"connectrpc.com/connect"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
)

// StaffForwarder forwards the management of staff and their groups to the
// identity service. The changes are writes and are never retried.
type StaffForwarder struct {
	identityv1connect.UnimplementedStaffServiceHandler
	client identityv1.StaffServiceClient
	edge   *Edge
}

func NewStaffForwarder(client identityv1.StaffServiceClient, edge *Edge) *StaffForwarder {
	return &StaffForwarder{client: client, edge: edge}
}

func (f *StaffForwarder) CreateStaff(
	ctx context.Context,
	req *connect.Request[identityv1.CreateStaffRequest],
) (*connect.Response[identityv1.CreateStaffResponse], error) {
	var out *identityv1.CreateStaffResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) ListStaff(
	ctx context.Context,
	req *connect.Request[identityv1.ListStaffRequest],
) (*connect.Response[identityv1.ListStaffResponse], error) {
	var out *identityv1.ListStaffResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) SetStaffGroups(
	ctx context.Context,
	req *connect.Request[identityv1.SetStaffGroupsRequest],
) (*connect.Response[identityv1.SetStaffGroupsResponse], error) {
	var out *identityv1.SetStaffGroupsResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SetStaffGroups(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) CreateStaffGroup(
	ctx context.Context,
	req *connect.Request[identityv1.CreateStaffGroupRequest],
) (*connect.Response[identityv1.CreateStaffGroupResponse], error) {
	var out *identityv1.CreateStaffGroupResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateStaffGroup(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) ListStaffGroups(
	ctx context.Context,
	req *connect.Request[identityv1.ListStaffGroupsRequest],
) (*connect.Response[identityv1.ListStaffGroupsResponse], error) {
	var out *identityv1.ListStaffGroupsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListStaffGroups(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) GetStaff(
	ctx context.Context,
	req *connect.Request[identityv1.GetStaffRequest],
) (*connect.Response[identityv1.GetStaffResponse], error) {
	var out *identityv1.GetStaffResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) UpdateStaffGroup(
	ctx context.Context,
	req *connect.Request[identityv1.UpdateStaffGroupRequest],
) (*connect.Response[identityv1.UpdateStaffGroupResponse], error) {
	var out *identityv1.UpdateStaffGroupResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateStaffGroup(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) ArchiveStaffGroup(
	ctx context.Context,
	req *connect.Request[identityv1.ArchiveStaffGroupRequest],
) (*connect.Response[identityv1.ArchiveStaffGroupResponse], error) {
	var out *identityv1.ArchiveStaffGroupResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ArchiveStaffGroup(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) EndStaff(
	ctx context.Context,
	req *connect.Request[identityv1.EndStaffRequest],
) (*connect.Response[identityv1.EndStaffResponse], error) {
	var out *identityv1.EndStaffResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.EndStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) RestoreStaff(
	ctx context.Context,
	req *connect.Request[identityv1.RestoreStaffRequest],
) (*connect.Response[identityv1.RestoreStaffResponse], error) {
	var out *identityv1.RestoreStaffResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RestoreStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) ResetStaffPassword(
	ctx context.Context,
	req *connect.Request[identityv1.ResetStaffPasswordRequest],
) (*connect.Response[identityv1.ResetStaffPasswordResponse], error) {
	var out *identityv1.ResetStaffPasswordResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResetStaffPassword(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *StaffForwarder) SetOwner(
	ctx context.Context,
	req *connect.Request[identityv1.SetOwnerRequest],
) (*connect.Response[identityv1.SetOwnerResponse], error) {
	var out *identityv1.SetOwnerResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SetOwner(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
