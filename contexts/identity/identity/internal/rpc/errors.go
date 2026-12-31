package rpc

import (
	"context"
	"log/slog"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

const (
	invalidRefreshMessage = "invalid refresh token"
	reasonDomain          = "identity"
)

var errTable = mustTable(
	grpcx.Rule{Target: identity.ErrAccountLocked, Code: codes.PermissionDenied, Message: "account locked", Reason: "ACCOUNT_LOCKED", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrInvalidCredentials, Code: codes.Unauthenticated, Message: "invalid credentials"},
	grpcx.Rule{Target: identity.ErrLoginBackoff, Code: codes.ResourceExhausted, Message: "too many failed logins, try again later", Reason: "LOGIN_BACKOFF", Domain: reasonDomain},
	grpcx.Rule{Target: store.ErrConflict, Code: codes.AlreadyExists, Message: "phone number already registered", Reason: "PHONE_TAKEN", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrEmailTaken, Code: codes.AlreadyExists, Message: "email address already confirmed", Reason: "EMAIL_TAKEN", Domain: reasonDomain},
	grpcx.Rule{Target: store.ErrInvalidCursor, Code: codes.InvalidArgument, Message: "invalid page cursor"},
	grpcx.Rule{Target: &identity.FieldError{Field: "phone"}, Code: codes.InvalidArgument, Reason: "PHONE_INVALID", Domain: reasonDomain},
	grpcx.Rule{Target: &identity.FieldError{Field: "display_name"}, Code: codes.InvalidArgument, Reason: "DISPLAY_NAME_INVALID", Domain: reasonDomain},
	grpcx.Rule{Target: &identity.FieldError{Field: "email"}, Code: codes.InvalidArgument, Reason: "EMAIL_INVALID", Domain: reasonDomain},
	grpcx.Rule{Target: &identity.FieldError{Field: "terms_version"}, Code: codes.InvalidArgument, Reason: "TERMS_OUTDATED", Domain: reasonDomain},
	grpcx.Rule{Target: &identity.FieldError{Field: "privacy_version"}, Code: codes.InvalidArgument, Reason: "PRIVACY_POLICY_OUTDATED", Domain: reasonDomain},
	grpcx.Rule{Target: &identity.FieldError{Field: "current_password"}, Code: codes.InvalidArgument},
	grpcx.Rule{Target: identity.ErrInvalidInput, Code: codes.InvalidArgument, Message: "invalid input"},
	grpcx.Rule{Target: identity.ErrInvalidToken, Code: codes.InvalidArgument, Message: "invalid reset token"},
	grpcx.Rule{Target: identity.ErrTokenExpired, Code: codes.InvalidArgument, Message: "reset token expired"},
	grpcx.Rule{Target: identity.ErrTokenAlreadyUsed, Code: codes.InvalidArgument, Message: "reset token already used"},
	grpcx.Rule{Target: store.ErrNotFound, Code: codes.NotFound, Message: "user not found"},
	grpcx.Rule{Target: store.ErrTokenNotFound, Code: codes.NotFound, Message: "reset token not found"},
	grpcx.Rule{Target: store.ErrAddressNotFound, Code: codes.NotFound, Message: "address not found"},
	grpcx.Rule{Target: store.ErrSessionNotFound, Code: codes.NotFound, Message: "session not found"},
	grpcx.Rule{Target: identity.ErrErasedTarget, Code: codes.FailedPrecondition, Message: "status change not allowed", Domain: "identity.platform", Reason: "USER_ERASED"},
	grpcx.Rule{Target: identity.ErrStatusPrecondition, Code: codes.FailedPrecondition, Message: "status change not allowed"},
	grpcx.Rule{Target: identity.ErrInvalidRefreshToken, Code: codes.Unauthenticated, Message: invalidRefreshMessage},
	grpcx.Rule{Target: store.ErrHandoffCapReached, Code: codes.ResourceExhausted, Message: "too many live handoff codes"},
	grpcx.Rule{Target: identity.ErrPasswordMismatch, Code: codes.PermissionDenied, Message: "password does not match", Reason: "CURRENT_PASSWORD_WRONG", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrOpenOrders, Code: codes.FailedPrecondition, Reason: "OPEN_ORDERS", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrOpenReturns, Code: codes.FailedPrecondition, Reason: "OPEN_RETURNS", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrOpenRefunds, Code: codes.FailedPrecondition, Reason: "OPEN_REFUNDS", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrWalletBalance, Code: codes.FailedPrecondition, Reason: "WALLET_BALANCE", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrWalletDebt, Code: codes.FailedPrecondition, Reason: "WALLET_DEBT", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrPendingPayouts, Code: codes.FailedPrecondition, Reason: "PENDING_PAYOUTS", Domain: reasonDomain},
	grpcx.Rule{Target: identity.ErrTooManyMails, Code: codes.ResourceExhausted, Message: "too many mails, try again later"},
	grpcx.Rule{Target: identity.ErrTooManyResets, Code: codes.ResourceExhausted, Message: "too many requests, try again later"},
	grpcx.Rule{Target: identity.ErrNoPendingEmail, Code: codes.FailedPrecondition, Message: "no pending email address"},
	grpcx.Rule{Target: identity.ErrMailNotDeliverable, Code: codes.FailedPrecondition, Message: "mail not deliverable"},
	grpcx.Rule{Target: identity.ErrInvalidMailLink, Code: codes.InvalidArgument, Message: "invalid or expired link"},
	grpcx.Rule{Target: identity.ErrRefreshUnavailable, Code: codes.Unavailable, Message: "service unavailable"},
)

func mustTable(rules ...grpcx.Rule) grpcx.ErrorTable {
	t, err := grpcx.NewErrorTable(rules...)
	if err != nil {
		panic(err)
	}
	return t
}

func statusErr(ctx context.Context, logger *slog.Logger, err error) error {
	return grpcx.Status(ctx, logger, err, errTable)
}

func orDefault(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l
}
