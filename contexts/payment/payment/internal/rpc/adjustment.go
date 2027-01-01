package rpc

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	maxCorrectionAmount = 9007199254740991
	maxSellerIDLen      = 64
	maxFurtherItems     = 20
)

var targetText = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,200}$`)

var furtherRules = []paymentv1.ReconciliationRule{
	paymentv1.ReconciliationRule_RECONCILIATION_RULE_SETTLEMENT_ENTRY,
	paymentv1.ReconciliationRule_RECONCILIATION_RULE_COD_SHARE,
	paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH,
}

func (h *Handler) CreateAdjustment(ctx context.Context, req *paymentv1.CreateAdjustmentRequest) (*paymentv1.CreateAdjustmentResponse, error) {
	principal, err := requireStaff(ctx, staffperm.WalletAdjust)
	if err != nil {
		return nil, err
	}
	if req.GetSellerId() == principal.ID {
		return nil, status.Error(codes.PermissionDenied, "nobody corrects the own wallet")
	}
	in, err := adjustmentAsked(req)
	if err != nil {
		return nil, err
	}
	in.RequestedBy = logx.PrincipalFP(principal.ID)
	ids := []string{in.SellerID, in.Key, in.CorrectsBatchID, in.Item.ID}
	for _, s := range in.AlsoSettles {
		ids = append(ids, s.ID)
	}
	if in.Reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING {
		found, err := h.svc.TargetExists(ctx, in)
		if err != nil {
			return nil, h.failHiding(ctx, err, ids...)
		}
		if !found {
			return nil, h.fail(ctx, store.ErrAdjustmentTarget)
		}
	}
	var out store.AdjustmentResult
	err = h.gate.Do(ctx, auditx.Event{
		ActorID:    principal.ID,
		Action:     auditx.ActionPaymentWalletAdjust,
		TargetType: auditx.TargetUser,
		TargetID:   in.SellerID,
		Metadata:   adjustmentMetadata(in),
	}, func(ctx context.Context) error {
		var cerr error
		out, cerr = h.svc.CreateAdjustment(ctx, in)
		return cerr
	})
	if err != nil {
		return nil, h.failHiding(ctx, err, ids...)
	}
	h.logger.InfoContext(ctx, "wallet corrected", "adjustment_id", out.ID, "reason", enumtext.Of(out.Reason),
		"already_booked", out.AlreadyBooked, "settled_items", len(out.Settled))
	res := &paymentv1.CreateAdjustmentResponse{Adjustment: toWireAdjustment(out.Adjustment), AlreadyBooked: out.AlreadyBooked}
	for _, s := range out.Settled {
		res.SettledItems = append(res.SettledItems, toWireSubject(s))
	}
	return res, nil
}

func (h *Handler) ListAdjustments(ctx context.Context, req *paymentv1.ListAdjustmentsRequest) (*paymentv1.ListAdjustmentsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.WalletAdjust); err != nil {
		return nil, err
	}
	rows, next, total, err := h.svc.ListAdjustments(ctx, req.GetSellerId(), req.GetPage().GetCursor(), pageSizeOf(req.GetPage()))
	if err != nil {
		return nil, h.failHiding(ctx, err, req.GetSellerId())
	}
	res := &paymentv1.ListAdjustmentsResponse{Page: &commonv1.PageResponse{NextCursor: next, Total: total}}
	for _, a := range rows {
		res.Adjustments = append(res.Adjustments, toWireAdjustment(a))
	}
	return res, nil
}

func pageSizeOf(page *commonv1.PageRequest) int {
	return pagination.Clamp(int(page.GetPageSize()), 20, 100)
}

func invalid(message string) error { return status.Error(codes.InvalidArgument, message) }

func adjustmentAsked(req *paymentv1.CreateAdjustmentRequest) (store.AdjustmentAsked, error) {
	in := store.AdjustmentAsked{
		Key: req.GetIdempotencyKey(), SellerID: req.GetSellerId(), Amount: req.GetAmount(), Reason: req.GetReason(),
	}
	switch {
	case in.SellerID == "" || utf8.RuneCountInString(in.SellerID) > maxSellerIDLen:
		return in, invalid("seller_id must be 1 to 64 characters")
	case in.Amount == 0 || in.Amount > maxCorrectionAmount || in.Amount < -maxCorrectionAmount:
		return in, invalid("amount must not be 0 or out of range")
	case !payment.ValidPayoutKey(in.Key):
		return in, invalid("idempotency_key is required: 1-64 characters of [A-Za-z0-9._:-]")
	case req.ExpectedBalance == nil:
		return in, invalid("expected_balance is required")
	}
	in.ExpectedBalance = req.GetExpectedBalance()
	switch in.Reason {
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING:
		return wrongBooking(req, in)
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID, paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF:
		if in.Amount < 0 {
			return in, invalid("amount must be above 0 for this reason")
		}
		if req.GetTarget() != nil || len(req.GetAlsoSettles()) > 0 {
			return in, invalid("this reason has no target")
		}
		return in, nil
	default:
		return in, invalid("reason is required")
	}
}

func wrongBooking(req *paymentv1.CreateAdjustmentRequest, in store.AdjustmentAsked) (store.AdjustmentAsked, error) {
	switch target := req.GetTarget().(type) {
	case *paymentv1.CreateAdjustmentRequest_CorrectsBatchId:
		in.CorrectsBatchID = strings.TrimSpace(target.CorrectsBatchId)
		if !targetText.MatchString(in.CorrectsBatchID) {
			return in, invalid("corrects_batch_id is not a batch id")
		}
	case *paymentv1.CreateAdjustmentRequest_Item:
		item, ok := subjectFromWire(target.Item)
		if !ok {
			return in, invalid("item needs a known rule and a subject")
		}
		in.Item = item
	default:
		return in, invalid("a wrong booking needs a target")
	}
	if len(req.GetAlsoSettles()) > maxFurtherItems {
		return in, invalid("also_settles has at most 20 items")
	}
	for _, wire := range req.GetAlsoSettles() {
		item, ok := subjectFromWire(wire)
		if !ok || !slices.Contains(furtherRules, wire.GetRule()) {
			return in, invalid("also_settles takes items of settlement_entry, cod_share and undo_batch")
		}
		if item == in.Item || slices.Contains(in.AlsoSettles, item) {
			return in, invalid("also_settles names an item twice")
		}
		in.AlsoSettles = append(in.AlsoSettles, item)
	}
	return in, nil
}

func subjectFromWire(item *paymentv1.ReconciliationItem) (store.ReconciliationSubject, bool) {
	rule := item.GetRule()
	s := store.ReconciliationSubject{Rule: enumtext.Of(rule), ID: strings.TrimSpace(item.GetSubjectId())}
	_, known := paymentv1.ReconciliationRule_name[int32(rule)]
	return s, known && rule != paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNSPECIFIED && targetText.MatchString(s.ID)
}

func adjustmentMetadata(in store.AdjustmentAsked) map[string]string {
	m := map[string]string{"reason": in.Reason.String(), "amount": strconv.FormatInt(in.Amount, 10), "key": in.Key}
	if in.CorrectsBatchID != "" {
		m["batch"] = in.CorrectsBatchID
	}
	if in.Item.Rule != "" {
		m["rule"], m["subject"] = in.Item.Rule, in.Item.ID
	}
	if n := len(in.AlsoSettles); n > 0 {
		m["also_settles"] = strconv.Itoa(n)
	}
	return m
}

func toWireSubject(s store.ReconciliationSubject) *paymentv1.ReconciliationItem {
	rule, _ := enumtext.Parse[paymentv1.ReconciliationRule](s.Rule)
	return &paymentv1.ReconciliationItem{Rule: rule, SubjectId: s.ID}
}

func toWireAdjustment(a store.Adjustment) *paymentv1.Adjustment {
	wire := &paymentv1.Adjustment{
		Id: a.ID, SellerId: a.SellerID, OrderId: a.OrderID, Amount: a.Amount, Reason: a.Reason,
		CorrectsBatchId: a.CorrectsBatchID, CreatedAt: timestamppb.New(a.CreatedAt),
	}
	if a.Item.Rule != "" {
		wire.Item = toWireSubject(a.Item)
	}
	return wire
}
