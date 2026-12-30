package edge

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1/evalv1connect"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	evalLabelScope = staffperm.EvalLabel
	evalAdminScope = staffperm.EvalAdmin
	aiUseScope     = "ai:use"
)

func requireScope(ctx context.Context, scope string) error {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	if !hasScope(p.scopes, scope) {
		return connect.NewError(connect.CodePermissionDenied, errors.New("insufficient scope"))
	}
	return nil
}

func evalCall[Req, Res any](
	ctx context.Context,
	e *Edge,
	scope string,
	write bool,
	req *connect.Request[Req],
	call func(context.Context, *Req) (*Res, error),
) (*connect.Response[Res], error) {
	if err := requireScope(ctx, scope); err != nil {
		return nil, err
	}
	var out *Res
	run := func(c context.Context) error {
		var err error
		out, err = call(c, req.Msg)
		return err
	}
	octx := e.outgoing(ctx, req.Header())
	var err error
	if write {
		err = e.callWrite(octx, run)
	} else {
		err = e.callRead(octx, run)
	}
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

type LabelingForwarder struct {
	evalv1connect.UnimplementedLabelingServiceHandler
	client evalv1.LabelingServiceClient
	edge   *Edge
}

func NewLabelingForwarder(client evalv1.LabelingServiceClient, edge *Edge) *LabelingForwarder {
	return &LabelingForwarder{client: client, edge: edge}
}

func (f *LabelingForwarder) NextTask(ctx context.Context, req *connect.Request[evalv1.NextTaskRequest]) (*connect.Response[evalv1.NextTaskResponse], error) {
	return evalCall(ctx, f.edge, evalLabelScope, true, req, func(c context.Context, m *evalv1.NextTaskRequest) (*evalv1.NextTaskResponse, error) {
		return f.client.NextTask(c, m)
	})
}

func (f *LabelingForwarder) SubmitLabel(ctx context.Context, req *connect.Request[evalv1.SubmitLabelRequest]) (*connect.Response[evalv1.SubmitLabelResponse], error) {
	return evalCall(ctx, f.edge, evalLabelScope, true, req, func(c context.Context, m *evalv1.SubmitLabelRequest) (*evalv1.SubmitLabelResponse, error) {
		return f.client.SubmitLabel(c, m)
	})
}

type EvalAdminForwarder struct {
	evalv1connect.UnimplementedEvalAdminServiceHandler
	client evalv1.EvalAdminServiceClient
	edge   *Edge
}

func NewEvalAdminForwarder(client evalv1.EvalAdminServiceClient, edge *Edge) *EvalAdminForwarder {
	return &EvalAdminForwarder{client: client, edge: edge}
}

func (f *EvalAdminForwarder) CreateBatch(ctx context.Context, req *connect.Request[evalv1.CreateBatchRequest]) (*connect.Response[evalv1.CreateBatchResponse], error) {
	return evalCall(ctx, f.edge, evalAdminScope, true, req, func(c context.Context, m *evalv1.CreateBatchRequest) (*evalv1.CreateBatchResponse, error) {
		return f.client.CreateBatch(c, m)
	})
}

func (f *EvalAdminForwarder) GetBatchReport(ctx context.Context, req *connect.Request[evalv1.GetBatchReportRequest]) (*connect.Response[evalv1.GetBatchReportResponse], error) {
	return evalCall(ctx, f.edge, evalAdminScope, false, req, func(c context.Context, m *evalv1.GetBatchReportRequest) (*evalv1.GetBatchReportResponse, error) {
		return f.client.GetBatchReport(c, m)
	})
}

func (f *EvalAdminForwarder) ListLabelerStats(ctx context.Context, req *connect.Request[evalv1.ListLabelerStatsRequest]) (*connect.Response[evalv1.ListLabelerStatsResponse], error) {
	return evalCall(ctx, f.edge, evalAdminScope, false, req, func(c context.Context, m *evalv1.ListLabelerStatsRequest) (*evalv1.ListLabelerStatsResponse, error) {
		return f.client.ListLabelerStats(c, m)
	})
}

func (f *EvalAdminForwarder) GetJudgeAgreement(ctx context.Context, req *connect.Request[evalv1.GetJudgeAgreementRequest]) (*connect.Response[evalv1.GetJudgeAgreementResponse], error) {
	return evalCall(ctx, f.edge, evalAdminScope, false, req, func(c context.Context, m *evalv1.GetJudgeAgreementRequest) (*evalv1.GetJudgeAgreementResponse, error) {
		return f.client.GetJudgeAgreement(c, m)
	})
}

func (f *EvalAdminForwarder) ListReviewItems(ctx context.Context, req *connect.Request[evalv1.ListReviewItemsRequest]) (*connect.Response[evalv1.ListReviewItemsResponse], error) {
	return evalCall(ctx, f.edge, evalAdminScope, false, req, func(c context.Context, m *evalv1.ListReviewItemsRequest) (*evalv1.ListReviewItemsResponse, error) {
		return f.client.ListReviewItems(c, m)
	})
}

func (f *EvalAdminForwarder) ResolveReviewItem(ctx context.Context, req *connect.Request[evalv1.ResolveReviewItemRequest]) (*connect.Response[evalv1.ResolveReviewItemResponse], error) {
	return evalCall(ctx, f.edge, evalAdminScope, true, req, func(c context.Context, m *evalv1.ResolveReviewItemRequest) (*evalv1.ResolveReviewItemResponse, error) {
		return f.client.ResolveReviewItem(c, m)
	})
}

type FeedbackForwarder struct {
	evalv1connect.UnimplementedFeedbackServiceHandler
	client evalv1.FeedbackServiceClient
	edge   *Edge
}

func NewFeedbackForwarder(client evalv1.FeedbackServiceClient, edge *Edge) *FeedbackForwarder {
	return &FeedbackForwarder{client: client, edge: edge}
}

func (f *FeedbackForwarder) RecordAssistantFeedback(ctx context.Context, req *connect.Request[evalv1.RecordAssistantFeedbackRequest]) (*connect.Response[evalv1.RecordAssistantFeedbackResponse], error) {
	return evalCall(ctx, f.edge, aiUseScope, true, req, func(c context.Context, m *evalv1.RecordAssistantFeedbackRequest) (*evalv1.RecordAssistantFeedbackResponse, error) {
		return f.client.RecordAssistantFeedback(c, m)
	})
}
