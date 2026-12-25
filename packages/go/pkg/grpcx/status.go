package grpcx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Rule is how one sentinel error is reported to the caller: the error to match
// with errors.Is, its gRPC code and, optionally, the client-facing message.
// An empty Message sends Target.Error(): the sentinel's own text, never the
// wrapped chain, so driver or upstream detail does not reach the caller.
// A Reason (UPPER_SNAKE_CASE, stable, for clients to branch on) with its Domain
// (the service name) adds a google.rpc.ErrorInfo detail to the status and logs
// the matched error; set both or neither. Metadata goes into that detail.
type Rule struct {
	Target   error
	Code     codes.Code
	Message  string
	Reason   string
	Domain   string
	Metadata map[string]string
}

// ErrorTable is an ordered list of Rules; the first rule whose Target matches
// the error with errors.Is wins, so the order is the precedence. The zero
// value is an empty table. Build one with NewErrorTable.
type ErrorTable struct {
	rules []Rule
}

var (
	errOKRule     = errors.New("a rule must not map an error to codes.OK")
	errHalfReason = errors.New("a rule needs both Reason and Domain, or neither")
)

// NewErrorTable returns a table that tries rules in the given order. It
// returns an error for a rule with a nil Target, which would match nothing,
// with codes.OK, which would report a failure as success, or with only one of
// Reason and Domain.
func NewErrorTable(rules ...Rule) (ErrorTable, error) {
	for i, r := range rules {
		if r.Target == nil {
			return ErrorTable{}, fmt.Errorf("grpcx: error rule %d has a nil Target", i)
		}
		if r.Code == codes.OK {
			return ErrorTable{}, fmt.Errorf("grpcx: error rule %d: %w", i, errOKRule)
		}
		if (r.Reason == "") != (r.Domain == "") {
			return ErrorTable{}, fmt.Errorf("grpcx: error rule %d: %w", i, errHalfReason)
		}
	}
	return ErrorTable{rules: slices.Clone(rules)}, nil
}

// safeWrappedMessages are the codes of an upstream status that may reach the
// caller when a handler wraps it, each with the fixed message that replaces the
// upstream text.
var safeWrappedMessages = map[codes.Code]string{
	codes.NotFound:           "not found",
	codes.InvalidArgument:    "invalid argument",
	codes.FailedPrecondition: "failed precondition",
	codes.AlreadyExists:      "already exists",
	codes.ResourceExhausted:  "resource exhausted",
	codes.Unavailable:        "unavailable",
	codes.DeadlineExceeded:   "deadline exceeded",
	codes.Canceled:           "canceled",
}

// Status converts err to a gRPC status error, evaluating in this order. An
// error that itself is a gRPC status with a code other than Unknown (for
// example auth.RequirePrincipal's) is returned unchanged; an error that only
// wraps one is not. context.Canceled and context.DeadlineExceeded map to
// codes.Canceled and codes.DeadlineExceeded and are logged at Info, not as
// errors: the caller went away or ran out of time. An error matching a table
// rule takes the first matching rule's code and its Message, or the Target's
// text when the Message is empty; a rule with a Reason also attaches an
// ErrorInfo detail and logs the error at Info with the method, code and reason.
// A Postgres unique violation maps to
// codes.AlreadyExists. An error wrapping a gRPC status with code NotFound,
// InvalidArgument, FailedPrecondition, AlreadyExists, ResourceExhausted,
// Unavailable, DeadlineExceeded or Canceled keeps that code with a fixed
// message and is logged at Warn. Any other error, including a wrapped status
// with another code, is logged at error level and becomes codes.Internal with
// the message "internal error", so driver or upstream text never reaches the
// caller. A nil err returns nil.
func Status(ctx context.Context, logger *slog.Logger, err error, t ErrorTable) error {
	if err == nil {
		return nil
	}
	if gs, ok := err.(interface{ GRPCStatus() *status.Status }); ok { //nolint:errorlint // a direct status only: a wrapped one is sanitised below
		if st := gs.GRPCStatus(); st != nil && st.Code() != codes.Unknown {
			return err
		}
	}
	if logger == nil {
		logger = slog.Default()
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		logger.InfoContext(ctx, "request deadline exceeded", "err", err)
		return status.Error(codes.DeadlineExceeded, context.DeadlineExceeded.Error())
	case errors.Is(err, context.Canceled):
		logger.InfoContext(ctx, "request canceled", "err", err)
		return status.Error(codes.Canceled, context.Canceled.Error())
	}
	for _, rule := range t.rules {
		if errors.Is(err, rule.Target) {
			return ruleStatus(ctx, logger, err, rule)
		}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		logger.WarnContext(ctx, "unique violation", "constraint", pgErr.ConstraintName, "err", err)
		return status.Error(codes.AlreadyExists, "already exists")
	}
	var wrapped interface{ GRPCStatus() *status.Status }
	if errors.As(err, &wrapped) {
		if st := wrapped.GRPCStatus(); st != nil {
			if msg, ok := safeWrappedMessages[st.Code()]; ok {
				logger.WarnContext(ctx, "upstream status", "code", st.Code().String(), "err", err)
				return status.Error(st.Code(), msg)
			}
		}
	}
	logger.ErrorContext(ctx, "unhandled error", "err", err)
	return status.Error(codes.Internal, internalMessage)
}

func ruleStatus(ctx context.Context, logger *slog.Logger, err error, rule Rule) error {
	msg := rule.Message
	if msg == "" {
		msg = rule.Target.Error()
	}
	st := status.New(rule.Code, msg)
	if rule.Reason == "" {
		return st.Err()
	}
	logger.InfoContext(ctx, "error rule matched",
		"method", grpcMethod(ctx), "code", rule.Code.String(), "reason", rule.Reason, "err", err)
	if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: rule.Reason, Domain: rule.Domain, Metadata: rule.Metadata}); derr == nil {
		st = withInfo
	}
	return st.Err()
}
