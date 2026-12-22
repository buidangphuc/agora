package grpcx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/grpcx"
)

func ruleMatchRecords(t *testing.T, logs string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(logs) {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if rec["msg"] == "error rule matched" {
			out = append(out, rec)
		}
	}
	return out
}

func TestStatusRuleWithReasonAttachesErrorInfo(t *testing.T) {
	table := mustTable(t, grpcx.Rule{
		Target: errTaken, Code: codes.FailedPrecondition, Message: "price changed",
		Reason: "PRICE_CHANGED", Domain: "team-order",
	})
	e := start(t, map[string]grpc.MethodHandler{
		"Buy": unary("Buy", func(ctx context.Context, _ *wrapperspb.StringValue) (proto.Message, error) {
			return nil, grpcx.Status(ctx, slog.New(slog.DiscardHandler), fmt.Errorf("quote at 10.0.0.5: %w", errTaken), table)
		}),
	})

	_, err := call(context.Background(), e.conn, "Buy", "")
	st, _ := status.FromError(err)
	if st.Code() != codes.FailedPrecondition || st.Message() != "price changed" {
		t.Fatalf("got %v, want FailedPrecondition %q", err, "price changed")
	}
	details := st.Details()
	if len(details) != 1 {
		t.Fatalf("got %d details, want 1", len(details))
	}
	info, ok := details[0].(*errdetails.ErrorInfo)
	if !ok {
		t.Fatalf("detail is %T, want ErrorInfo", details[0])
	}
	if info.GetReason() != "PRICE_CHANGED" || info.GetDomain() != "team-order" || len(info.GetMetadata()) != 0 {
		t.Errorf("ErrorInfo = %v, want only reason PRICE_CHANGED and domain team-order", info)
	}
}

func TestStatusRuleWithReasonLogsCauseOnce(t *testing.T) {
	table := mustTable(t, grpcx.Rule{
		Target: errTaken, Code: codes.FailedPrecondition, Message: "price changed",
		Reason: "PRICE_CHANGED", Domain: "team-order",
	})
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	e := start(t, map[string]grpc.MethodHandler{
		"Buy": unary("Buy", func(ctx context.Context, _ *wrapperspb.StringValue) (proto.Message, error) {
			err := grpcx.Status(ctx, logger, fmt.Errorf("compare quote: %w", errTaken), table)
			return nil, grpcx.Status(ctx, logger, err, table)
		}),
	})

	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-principal-id", "buyer-secret")
	if _, err := call(ctx, e.conn, "Buy", "payload-secret"); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("got %v, want FailedPrecondition", err)
	}

	recs := ruleMatchRecords(t, logs.String())
	if len(recs) != 1 {
		t.Fatalf("got %d cause records, want 1:\n%s", len(recs), logs.String())
	}
	want := map[string]any{
		"level":  "INFO",
		"method": "/test.v1.Test/Buy",
		"code":   "FailedPrecondition",
		"reason": "PRICE_CHANGED",
		"err":    "compare quote: name taken",
	}
	for k, v := range want {
		if recs[0][k] != v {
			t.Errorf("%s = %v, want %v", k, recs[0][k], v)
		}
	}
	for _, leak := range []string{"buyer-secret", "payload-secret"} {
		if strings.Contains(logs.String(), leak) {
			t.Errorf("log leaks %q:\n%s", leak, logs.String())
		}
	}
}

func TestStatusRuleWithoutReasonIsUnchanged(t *testing.T) {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	table := mustTable(t, grpcx.Rule{Target: errNotFound, Code: codes.NotFound, Message: "not_found"})

	err := grpcx.Status(context.Background(), logger, fmt.Errorf("lookup 7: %w", errNotFound), table)
	st, _ := status.FromError(err)
	if !proto.Equal(st.Proto(), status.New(codes.NotFound, "not_found").Proto()) {
		t.Errorf("status = %v, want NotFound not_found without details", st.Proto())
	}
	if logs.Len() != 0 {
		t.Errorf("a rule without a reason must not log, got %s", logs)
	}
}

func TestNewErrorTableRejectsHalfSetReason(t *testing.T) {
	for name, r := range map[string]grpcx.Rule{
		"reason without domain": {Target: errTaken, Code: codes.AlreadyExists, Reason: "NAME_TAKEN"},
		"domain without reason": {Target: errTaken, Code: codes.AlreadyExists, Domain: "team-order"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := grpcx.NewErrorTable(r); err == nil {
				t.Fatal("NewErrorTable: want an error")
			}
		})
	}
}
