package rpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const readScope = "verification.read"

var errSelfReview = errors.New("reviewers cannot review their own submission")

type Handler struct {
	verificationv1.UnimplementedVerificationServiceServer
	svc    *verification.VerificationService
	gate   *auditx.Gate
	logger *slog.Logger
	errs   grpcx.ErrorTable
}

func NewHandler(svc *verification.VerificationService, audit auditx.Writer, logger *slog.Logger) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("rpc: service is required")
	}
	if logger == nil {
		return nil, errors.New("rpc: logger is required")
	}
	errs, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: verification.ErrEmptyUser, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrInvalidDocType, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrEmptyDocRef, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrEmptyID, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrInvalidReview, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrUploadType, Code: codes.InvalidArgument, Reason: "UPLOAD_TYPE_INVALID", Domain: "verification"},
		grpcx.Rule{Target: verification.ErrUploadSize, Code: codes.InvalidArgument, Reason: "UPLOAD_SIZE_INVALID", Domain: "verification", Metadata: map[string]string{"limit": strconv.Itoa(verification.MaxUploadBytes)}},
		grpcx.Rule{Target: verification.ErrInvalidUpload, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrTooManyDocs, Code: codes.InvalidArgument, Reason: "DOCUMENT_LIMIT", Domain: "verification", Metadata: map[string]string{"limit": strconv.Itoa(verification.MaxDocuments)}},
		grpcx.Rule{Target: verification.ErrInvalidReason, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrInvalidStatus, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrInvalidCursor, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrInvalidIndex, Code: codes.InvalidArgument},
		grpcx.Rule{Target: verification.ErrInvalidIDs, Code: codes.InvalidArgument},
		grpcx.Rule{Target: store.ErrGrantInvalid, Code: codes.InvalidArgument, Reason: "UPLOAD_GRANT_INVALID", Domain: "verification"},
		grpcx.Rule{Target: store.ErrGrantExpired, Code: codes.FailedPrecondition, Reason: "UPLOAD_GRANT_EXPIRED", Domain: "verification"},
		grpcx.Rule{Target: store.ErrGrantCapReached, Code: codes.ResourceExhausted, Reason: "UPLOAD_GRANT_LIMIT", Domain: "verification", Metadata: map[string]string{"limit": strconv.Itoa(verification.MaxOpenGrants)}},
		grpcx.Rule{Target: verification.ErrObjectMissing, Code: codes.FailedPrecondition, Reason: "DOCUMENT_NOT_UPLOADED", Domain: "verification"},
		grpcx.Rule{Target: verification.ErrObjectMismatch, Code: codes.FailedPrecondition, Reason: "DOCUMENT_MISMATCH", Domain: "verification"},
		grpcx.Rule{Target: verification.ErrDocumentChanged, Code: codes.FailedPrecondition, Reason: "DOCUMENT_CHANGED", Domain: "verification"},
		grpcx.Rule{Target: store.ErrNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: store.ErrAlreadyReviewed, Code: codes.FailedPrecondition, Reason: "SUBMISSION_ALREADY_REVIEWED", Domain: "verification"},
		grpcx.Rule{Target: errSelfReview, Code: codes.PermissionDenied, Reason: "OWN_SUBMISSION", Domain: "verification"},
	)
	if err != nil {
		return nil, err
	}
	return &Handler{svc: svc, gate: auditx.NewGate(audit, logger), logger: logger, errs: errs}, nil
}

func Register(srv *grpc.Server, h *Handler) {
	verificationv1.RegisterVerificationServiceServer(srv, h)
}

func (h *Handler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}

func knownType(p auth.Principal) bool {
	return p.Type == auth.TypeUser || p.Type == auth.TypeService
}

func caller(ctx context.Context) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !knownType(p) {
		return auth.Principal{}, status.Error(codes.Unauthenticated, "authentication required")
	}
	return p, nil
}

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	if _, err := auth.RequireUser(ctx); err != nil {
		return auth.Principal{}, err
	}
	return auth.RequireScopes(ctx, permission)
}

func (h *Handler) SubmitKyc(ctx context.Context, req *verificationv1.SubmitKycRequest) (*verificationv1.SubmitKycResponse, error) {
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	refs := append([]string{req.GetDocRef()}, req.GetAdditionalDocRefs()...)
	sub, err := h.svc.SubmitDocuments(ctx, p.ID, enumtext.Of(req.GetDocumentType()), refs)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	state, err := toProtoStatus(sub.Status)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &verificationv1.SubmitKycResponse{Id: sub.ID, Status: state}, nil
}

func (h *Handler) GetVerificationStatus(ctx context.Context, req *verificationv1.GetVerificationStatusRequest) (*verificationv1.GetVerificationStatusResponse, error) {
	p, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	userID := req.GetUserId()
	showReason := true
	if userID == "" || userID == p.ID {
		if p, err = auth.RequireUser(ctx); err != nil {
			return nil, err
		}
		userID = p.ID
	} else if p.Type == auth.TypeService {
		if _, err = auth.RequireScopes(ctx, readScope); err != nil {
			return nil, err
		}
		showReason = false
	} else if _, err = requireStaff(ctx, staffperm.KycView); err != nil {
		return nil, err
	}
	sub, err := h.svc.Latest(ctx, userID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if sub == nil {
		return &verificationv1.GetVerificationStatusResponse{Status: verificationv1.VerificationStatus_VERIFICATION_STATUS_NOT_SUBMITTED}, nil
	}
	state, err := toProtoStatus(sub.Status)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	resp := &verificationv1.GetVerificationStatusResponse{Status: state, Badge: sub.Status == store.StatusVerified}
	if showReason && sub.Status == store.StatusRejected {
		resp.RejectReason, _ = enumtext.Parse[verificationv1.KycRejectReason](sub.ReasonCode)
	}
	return resp, nil
}

func (h *Handler) CreateKycUploadUrl(ctx context.Context, req *verificationv1.CreateKycUploadUrlRequest) (*verificationv1.CreateKycUploadUrlResponse, error) { //nolint:revive // bound to generated interface
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	up, err := h.svc.CreateUpload(ctx, p.ID, req.GetContentType(), req.GetSizeBytes())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &verificationv1.CreateKycUploadUrlResponse{UploadUrl: up.URL, DocRef: up.DocRef, ExpiresAt: timestamppb.New(up.ExpiresAt)}, nil
}

func (h *Handler) ListKycSubmissions(ctx context.Context, req *verificationv1.ListKycSubmissionsRequest) (*verificationv1.ListKycSubmissionsResponse, error) {
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	if _, err := requireStaff(ctx, staffperm.KycView); err != nil {
		return nil, err
	}
	var want store.Status
	switch req.GetStatus() {
	case verificationv1.VerificationStatus_VERIFICATION_STATUS_UNSPECIFIED:
	case verificationv1.VerificationStatus_VERIFICATION_STATUS_PENDING:
		want = store.StatusPending
	case verificationv1.VerificationStatus_VERIFICATION_STATUS_VERIFIED:
		want = store.StatusVerified
	case verificationv1.VerificationStatus_VERIFICATION_STATUS_REJECTED:
		want = store.StatusRejected
	default:
		return nil, h.fail(ctx, verification.ErrInvalidStatus)
	}
	page, err := h.svc.List(ctx, want, req.GetPage().GetCursor(), req.GetPage().GetPageSize())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*verificationv1.KycSubmission, 0, len(page.Submissions))
	for _, s := range page.Submissions {
		docType, _ := enumtext.Parse[verificationv1.KycDocumentType](s.DocType)
		reason, _ := enumtext.Parse[verificationv1.KycRejectReason](s.ReasonCode)
		state, err := toProtoStatus(s.Status)
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		m := &verificationv1.KycSubmission{
			Id: s.ID, UserId: s.UserID, DocumentType: docType, Status: state,
			DocumentCount: int32(s.DocumentCount), //nolint:gosec // bounded by per-submission document cap
			RejectReason:  reason, CreatedAt: timestamppb.New(s.CreatedAt),
		}
		if s.ReviewedAt != nil {
			m.ReviewedAt = timestamppb.New(*s.ReviewedAt)
		}
		out = append(out, m)
	}
	return &verificationv1.ListKycSubmissionsResponse{
		Submissions: out,
		Page:        &commonv1.PageResponse{NextCursor: page.NextCursor, Total: -1},
	}, nil
}

func (h *Handler) GetKycDocumentUrl(ctx context.Context, req *verificationv1.GetKycDocumentUrlRequest) (*verificationv1.GetKycDocumentUrlResponse, error) { //nolint:revive // bound to generated interface
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	p, err := requireStaff(ctx, staffperm.KycOpenDocument)
	if err != nil {
		return nil, err
	}
	sub, doc, err := h.svc.Document(ctx, req.GetSubmissionId(), req.GetIndex())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	ev := auditx.Event{
		ActorID:    p.ID,
		Action:     auditx.ActionKycDocumentView,
		TargetType: auditx.TargetKycSubmission,
		TargetID:   sub.ID,
		Metadata:   map[string]string{"user_id": sub.UserID, "index": strconv.Itoa(int(req.GetIndex()))},
	}
	var url string
	var exp time.Time
	err = h.gate.Do(ctx, ev, func(ctx context.Context) error {
		var uerr error
		url, exp, uerr = h.svc.DocumentURL(ctx, doc)
		return uerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &verificationv1.GetKycDocumentUrlResponse{Url: url, ExpiresAt: timestamppb.New(exp)}, nil
}

func (h *Handler) GetPublicBadges(ctx context.Context, req *verificationv1.GetPublicBadgesRequest) (*verificationv1.GetPublicBadgesResponse, error) {
	verified, ids, err := h.svc.Badges(ctx, req.GetUserIds())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*verificationv1.PublicBadge, 0, len(ids))
	for _, id := range ids {
		out = append(out, &verificationv1.PublicBadge{UserId: id, Verified: verified[id]})
	}
	return &verificationv1.GetPublicBadgesResponse{Badges: out}, nil
}

func (h *Handler) ReviewKyc(ctx context.Context, req *verificationv1.ReviewKycRequest) (*verificationv1.ReviewKycResponse, error) {
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	p, err := requireStaff(ctx, staffperm.KycDecide)
	if err != nil {
		return nil, err
	}
	sub, err := h.svc.Get(ctx, req.GetId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if sub.UserID == p.ID {
		return nil, h.fail(ctx, errSelfReview)
	}
	decision := req.GetReviewDecision()
	if enumtext.Of(decision) == "" {
		return nil, h.fail(ctx, verification.ErrInvalidReview)
	}
	if sub.Status != store.StatusPending {
		return nil, h.fail(ctx, store.ErrAlreadyReviewed)
	}
	if err := verification.ValidateReason(decision, req.GetRejectReason()); err != nil {
		return nil, h.fail(ctx, err)
	}
	if decision == verificationv1.KycDecision_KYC_DECISION_APPROVE {
		if err := h.svc.CheckDocuments(ctx, sub.ID); err != nil {
			return nil, h.fail(ctx, err)
		}
	}
	ev := auditx.Event{
		ActorID:    p.ID,
		Action:     auditx.ActionKycReview,
		TargetType: auditx.TargetKycSubmission,
		TargetID:   sub.ID,
		Metadata:   map[string]string{"user_id": sub.UserID, "decision": enumtext.Of(decision), "reason_code": enumtext.Of(req.GetRejectReason())},
	}
	var st store.Status
	err = h.gate.Do(ctx, ev, func(ctx context.Context) error {
		var rerr error
		st, rerr = h.svc.ReviewWithReason(ctx, req.GetId(), decision, req.GetRejectReason())
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	state, err := toProtoStatus(st)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &verificationv1.ReviewKycResponse{Status: state}, nil
}

func toProtoStatus(s store.Status) (verificationv1.VerificationStatus, error) {
	switch s {
	case store.StatusVerified:
		return verificationv1.VerificationStatus_VERIFICATION_STATUS_VERIFIED, nil
	case store.StatusRejected:
		return verificationv1.VerificationStatus_VERIFICATION_STATUS_REJECTED, nil
	case store.StatusPending:
		return verificationv1.VerificationStatus_VERIFICATION_STATUS_PENDING, nil
	default:
		return verificationv1.VerificationStatus_VERIFICATION_STATUS_UNSPECIFIED, fmt.Errorf("unknown KYC status %q", s)
	}
}
