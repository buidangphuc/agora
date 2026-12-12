package upstream

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"

	evalv1 "github.com/buidangphuc/team-gateway/generated/platform/eval/v1"
)

type fakeLabeling struct {
	evalv1.UnimplementedLabelingServiceServer
}

func (fakeLabeling) NextTask(context.Context, *evalv1.NextTaskRequest) (*evalv1.NextTaskResponse, error) {
	return &evalv1.NextTaskResponse{}, nil
}

type fakeEvalAdmin struct {
	evalv1.UnimplementedEvalAdminServiceServer
}

func (fakeEvalAdmin) ListLabelerStats(context.Context, *evalv1.ListLabelerStatsRequest) (*evalv1.ListLabelerStatsResponse, error) {
	return &evalv1.ListLabelerStatsResponse{NextPageToken: "tok"}, nil
}

type fakeFeedback struct {
	evalv1.UnimplementedFeedbackServiceServer
}

func (fakeFeedback) RecordAssistantFeedback(context.Context, *evalv1.RecordAssistantFeedbackRequest) (*evalv1.RecordAssistantFeedbackResponse, error) {
	return &evalv1.RecordAssistantFeedbackResponse{Stored: true}, nil
}

func TestDialNamesTheEvalUpstreamAndBuildsThreeEvalClients(t *testing.T) {
	c, err := Dial(time.Second, []Addr{{Name: "eval", Address: "127.0.0.1:1"}})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	for name, ok := range map[string]bool{
		"Labeling":  c.Labeling != nil,
		"EvalAdmin": c.EvalAdmin != nil,
		"Feedback":  c.Feedback != nil,
	} {
		if !ok {
			t.Errorf("eval client %s not built from the eval upstream", name)
		}
	}
}

func TestDialEvalClientsShareOneConnToTheEvalAddress(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	evalv1.RegisterLabelingServiceServer(srv, fakeLabeling{})
	evalv1.RegisterEvalAdminServiceServer(srv, fakeEvalAdmin{})
	evalv1.RegisterFeedbackServiceServer(srv, fakeFeedback{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	c, err := Dial(2*time.Second, []Addr{{Name: "eval", Address: lis.Addr().String()}})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	if c.Labeling == nil || c.EvalAdmin == nil || c.Feedback == nil {
		t.Fatal("eval clients not built")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.Labeling.NextTask(ctx, &evalv1.NextTaskRequest{}); err != nil {
		t.Fatalf("Labeling.NextTask: %v", err)
	}
	st, err := c.EvalAdmin.ListLabelerStats(ctx, &evalv1.ListLabelerStatsRequest{})
	if err != nil || st.GetNextPageToken() != "tok" {
		t.Fatalf("EvalAdmin.ListLabelerStats = %v, %v", st, err)
	}
	fb, err := c.Feedback.RecordAssistantFeedback(ctx, &evalv1.RecordAssistantFeedbackRequest{RequestId: "r", Helpful: true})
	if err != nil || !fb.GetStored() {
		t.Fatalf("Feedback.RecordAssistantFeedback = %v, %v", fb, err)
	}
}
