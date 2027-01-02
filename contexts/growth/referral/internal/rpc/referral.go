package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/referral"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

type Handler struct {
	referralv1.UnimplementedReferralServiceServer
	svc    *referral.Service
	logger *slog.Logger
	errs   grpcx.ErrorTable
}

const reasonDomain = "referral"

func NewHandler(svc *referral.Service, logger *slog.Logger) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("rpc: service is required")
	}
	if logger == nil {
		return nil, errors.New("rpc: logger is required")
	}
	errs, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: referral.ErrEmptyUser, Code: codes.Unauthenticated},
		grpcx.Rule{Target: referral.ErrEmptyCode, Code: codes.InvalidArgument},
		grpcx.Rule{Target: referral.ErrCodeNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: referral.ErrUserErased, Code: codes.NotFound, Message: "user not found"},
		grpcx.Rule{Target: referral.ErrSelfReferral, Code: codes.FailedPrecondition, Message: referral.ErrSelfReferral.Error(), Reason: "SELF_REFERRAL", Domain: reasonDomain},
		grpcx.Rule{Target: referral.ErrAlreadyRedeemed, Code: codes.FailedPrecondition, Message: referral.ErrAlreadyRedeemed.Error(), Reason: "ALREADY_REDEEMED", Domain: reasonDomain},
		grpcx.Rule{Target: referral.ErrAccountUnknown, Code: codes.FailedPrecondition, Message: referral.ErrNotEligible.Error(), Reason: "REGISTRATION_PENDING", Domain: reasonDomain},
		grpcx.Rule{Target: referral.ErrAlreadyBought, Code: codes.FailedPrecondition, Message: referral.ErrNotEligible.Error(), Reason: "ALREADY_PURCHASED", Domain: reasonDomain},
		grpcx.Rule{Target: referral.ErrNotEligible, Code: codes.FailedPrecondition, Message: referral.ErrNotEligible.Error(), Reason: "NOT_ELIGIBLE", Domain: reasonDomain},
		grpcx.Rule{Target: referral.ErrReferrerCapped, Code: codes.FailedPrecondition, Message: referral.ErrReferrerCapped.Error(), Reason: "REFERRER_CAPPED", Domain: reasonDomain},
		grpcx.Rule{Target: referral.ErrEmptyRewardID, Code: codes.InvalidArgument},
		grpcx.Rule{Target: referral.ErrInvalidStatus, Code: codes.InvalidArgument},
		grpcx.Rule{Target: referral.ErrInvalidResolution, Code: codes.InvalidArgument},
		grpcx.Rule{Target: referral.ErrInvalidNote, Code: codes.InvalidArgument},
		grpcx.Rule{Target: referral.ErrRewardNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: referral.ErrRewardNotHeld, Code: codes.FailedPrecondition, Reason: "REWARD_NOT_HELD", Domain: reasonDomain},
	)
	if err != nil {
		return nil, err
	}
	return &Handler{svc: svc, logger: logger, errs: errs}, nil
}

func Register(srv *grpc.Server, h *Handler) {
	referralv1.RegisterReferralServiceServer(srv, h)
}

func (h *Handler) fail(ctx context.Context, err error) error {
	out := grpcx.Status(ctx, h.logger, err, h.errs)
	if errors.Is(err, referral.ErrNotEligible) && !errors.Is(err, referral.ErrAccountUnknown) && !errors.Is(err, referral.ErrAlreadyBought) {
		return withMetadata(out, map[string]string{"max_account_age_seconds": strconv.FormatInt(h.maxAccountAgeSeconds(), 10)})
	}
	return out
}

func (h *Handler) maxAccountAgeSeconds() int64 {
	return int64(h.svc.RedeemMaxAccountAge() / time.Second)
}

func withMetadata(err error, metadata map[string]string) error {
	st := status.Convert(err)
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if out, derr := status.New(st.Code(), st.Message()).WithDetails(&errdetails.ErrorInfo{Domain: info.GetDomain(), Reason: info.GetReason(), Metadata: metadata}); derr == nil {
				return out.Err()
			}
		}
	}
	return err
}

func (h *Handler) CreateReferralCode(ctx context.Context, _ *referralv1.CreateReferralCodeRequest) (*referralv1.CreateReferralCodeResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	code, err := h.svc.CreateCode(ctx, p.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &referralv1.CreateReferralCodeResponse{Code: code}, nil
}

func (h *Handler) GetMyReferral(ctx context.Context, _ *referralv1.GetMyReferralRequest) (*referralv1.GetMyReferralResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	mr, err := h.svc.GetMyReferral(ctx, p.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &referralv1.GetMyReferralResponse{
		Code:         mr.Code,
		InvitedCount: mr.InvitedCount,
		RewardsTotal: mr.RewardsTotal,
		PendingXu:    mr.PendingXU,
		ReleasedXu:   mr.ReleasedXU,

		RedeemMaxAccountAgeSeconds: h.maxAccountAgeSeconds(),
	}, nil
}

func (h *Handler) RedeemReferral(ctx context.Context, req *referralv1.RedeemReferralRequest) (*referralv1.RedeemReferralResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Redeem(ctx, p.ID, req.GetCode()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &referralv1.RedeemReferralResponse{}, nil
}

func (h *Handler) ListReferralRewards(ctx context.Context, req *referralv1.ListReferralRewardsRequest) (*referralv1.ListReferralRewardsResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	rewards, nextCursor, err := h.svc.ListRewards(ctx, p.ID, req)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &referralv1.ListReferralRewardsResponse{
		Rewards: rewards,
		Page:    &commonv1.PageResponse{NextCursor: nextCursor, Total: int64(len(rewards))},
	}, nil
}
