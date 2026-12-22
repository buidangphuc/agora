package edge

import (
	"context"

	"connectrpc.com/connect"

	engagementv1 "github.com/buidangphuc/team-gateway/generated/platform/engagement/v1"
)

// ── Product Q&A ──

func (f *EngagementForwarder) AskQuestion(
	ctx context.Context, req *connect.Request[engagementv1.AskQuestionRequest],
) (*connect.Response[engagementv1.AskQuestionResponse], error) {
	var out *engagementv1.AskQuestionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.AskQuestion(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) AnswerQuestion(
	ctx context.Context, req *connect.Request[engagementv1.AnswerQuestionRequest],
) (*connect.Response[engagementv1.AnswerQuestionResponse], error) {
	var out *engagementv1.AnswerQuestionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.AnswerQuestion(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListQuestionsByListing(
	ctx context.Context, req *connect.Request[engagementv1.ListQuestionsByListingRequest],
) (*connect.Response[engagementv1.ListQuestionsByListingResponse], error) {
	var out *engagementv1.ListQuestionsByListingResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListQuestionsByListing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
