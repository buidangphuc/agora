package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/idempotency"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/store"
)

const (
	defaultPage = 20
	maxPage     = 100
	maxMoves    = 50

	refusalDomain = "logistics"
)

var (
	errNoteLength = errors.New("note is too long")
	errMovesCount = errors.New("between 1 and 50 moves")
)

var refusalTable = mustRefusalTable()

func mustRefusalTable() grpcx.ErrorTable {
	t, err := grpcx.NewErrorTable(
		grpcx.Rule{
			Target: errNoteLength, Code: codes.InvalidArgument, Reason: "PARCEL_NOTE_LENGTH", Domain: refusalDomain,
			Metadata: map[string]string{"max": strconv.Itoa(parcel.MaxNote)},
		},
		grpcx.Rule{
			Target: errMovesCount, Code: codes.InvalidArgument, Reason: "PARCEL_MOVES_COUNT", Domain: refusalDomain,
			Metadata: map[string]string{"min": "1", "max": strconv.Itoa(maxMoves)},
		},
	)
	if err != nil {
		panic(err)
	}
	return t
}

func (h *Handler) refuse(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, refusalTable)
}

type Store interface {
	Move(ctx context.Context, c store.MoveCommand) (parcel.Parcel, error)
	Get(ctx context.Context, code string) (parcel.Parcel, []parcel.Event, error)
	ByOrder(ctx context.Context, orderID string) ([]parcel.Parcel, error)
	List(ctx context.Context, f store.Filter) ([]parcel.Parcel, error)
	Stats(ctx context.Context, at, stuckBefore, dayStart time.Time) (store.Stats, error)
}

type Handler struct {
	logisticsv1.UnimplementedLogisticsServiceServer
	store      Store
	gate       *auditx.Gate
	stuckAfter time.Duration
	logger     *slog.Logger
}

func NewHandler(s Store, audit auditx.Writer, stuckAfter time.Duration, logger *slog.Logger) *Handler {
	return &Handler{store: s, gate: auditx.NewGate(audit, logger), stuckAfter: stuckAfter, logger: logger}
}

func Register(s grpc.ServiceRegistrar, h *Handler) { logisticsv1.RegisterLogisticsServiceServer(s, h) }

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	if _, err := auth.RequireUser(ctx); err != nil {
		return auth.Principal{}, err
	}
	return auth.RequireScopes(ctx, permission)
}

func invalid(message string) error { return status.Error(codes.InvalidArgument, message) }

func (h *Handler) internal(ctx context.Context, op string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return status.FromContextError(err).Err()
	}
	h.logger.ErrorContext(ctx, "logistics call failed", "op", op, "error", err)
	return status.Error(codes.Internal, "internal error")
}

func (h *Handler) ListParcels(ctx context.Context, req *logisticsv1.ListParcelsRequest) (*logisticsv1.ListParcelsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.ShipmentView); err != nil {
		return nil, err
	}
	offset, err := pagination.DecodeOffset(req.GetPageToken())
	if err != nil {
		return nil, invalid("invalid page token")
	}
	size := pagination.Clamp(int(req.GetPageSize()), defaultPage, maxPage)
	if strings.ContainsRune(req.GetSearch()+req.GetShopId(), 0) {
		return nil, invalid("invalid filter")
	}
	now := time.Now()
	f := store.Filter{
		ToProvince: int32(req.GetToProvince()), ShopID: req.GetShopId(), Search: req.GetSearch(),
		LateOnly: req.GetLateOnly(), StuckOnly: req.GetStuckOnly(),
		Now: now, StuckBefore: now.Add(-h.stuckAfter), Limit: size + 1, Offset: offset,
	}
	for _, s := range req.GetStates() {
		text := enumtext.Of(s)
		if text == "" {
			return nil, invalid("unknown state")
		}
		f.States = append(f.States, parcel.State(text))
	}
	if req.GetCreatedFrom() != nil {
		at := req.GetCreatedFrom().AsTime()
		f.CreatedFrom = &at
	}
	if req.GetCreatedTo() != nil {
		at := req.GetCreatedTo().AsTime()
		f.CreatedTo = &at
	}
	found, err := h.store.List(ctx, f)
	if err != nil {
		return nil, h.internal(ctx, "list", err)
	}
	resp := &logisticsv1.ListParcelsResponse{}
	if len(found) > size {
		found = found[:size]
		resp.NextPageToken = pagination.EncodeOffset(offset + size)
	}
	for _, p := range found {
		resp.Parcels = append(resp.Parcels, parcelWire(p))
	}
	return resp, nil
}

func (h *Handler) GetParcel(ctx context.Context, req *logisticsv1.GetParcelRequest) (*logisticsv1.GetParcelResponse, error) {
	if _, err := requireStaff(ctx, staffperm.ShipmentView); err != nil {
		return nil, err
	}
	if req.GetCode() == "" || strings.ContainsRune(req.GetCode(), 0) {
		return nil, invalid("code is required")
	}
	p, history, err := h.store.Get(ctx, req.GetCode())
	if errors.Is(err, parcel.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "parcel not found")
	}
	if err != nil {
		return nil, h.internal(ctx, "get", err)
	}
	resp := &logisticsv1.GetParcelResponse{Parcel: parcelWire(p)}
	for _, e := range history {
		resp.Events = append(resp.Events, eventWire(e))
	}
	return resp, nil
}

func (h *Handler) GetParcelStats(ctx context.Context, _ *logisticsv1.GetParcelStatsRequest) (*logisticsv1.GetParcelStatsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.ShipmentView); err != nil {
		return nil, err
	}
	now := time.Now()
	dayStart := vntime.Day(now).Add(-vntime.Offset)
	stats, err := h.store.Stats(ctx, now, now.Add(-h.stuckAfter), dayStart)
	if err != nil {
		return nil, h.internal(ctx, "stats", err)
	}
	resp := &logisticsv1.GetParcelStatsResponse{Late: stats.Late, Stuck: stats.Stuck, DeliveredToday: stats.DeliveredToday}
	for _, s := range parcel.States {
		if n := stats.ByState[s]; n > 0 {
			resp.States = append(resp.States, &logisticsv1.ParcelStateCount{State: stateWire(s), Count: n})
		}
	}
	return resp, nil
}

func (h *Handler) command(ctx context.Context, actorID string, req *logisticsv1.MoveParcelRequest) (store.MoveCommand, error) {
	to := enumtext.Of(req.GetToState())
	reason := enumtext.Of(req.GetReason())
	switch {
	case req.GetCode() == "" || req.GetRequestKey() == "":
		return store.MoveCommand{}, invalid("code and request_key are required")
	case len(req.GetRequestKey()) > idempotency.MaxLen:
		return store.MoveCommand{}, invalid("request_key is too long")
	case to == "":
		return store.MoveCommand{}, invalid("unknown to_state")
	case reason == "" && req.GetReason() != logisticsv1.ParcelReason_PARCEL_REASON_UNSPECIFIED:
		return store.MoveCommand{}, invalid("unknown reason")
	case utf8.RuneCountInString(req.GetNote()) > parcel.MaxNote:
		return store.MoveCommand{}, h.refuse(ctx, errNoteLength)
	case strings.ContainsRune(req.GetCode()+req.GetRequestKey()+req.GetNote(), 0):
		return store.MoveCommand{}, invalid("invalid characters")
	}
	return store.MoveCommand{
		Code: req.GetCode(), RequestKey: req.GetRequestKey(), ActorID: actorID, Note: req.GetNote(),
		To: parcel.State(to), Reason: parcel.Reason(reason), ExpectedVersion: req.GetExpectedVersion(),
	}, nil
}

func (h *Handler) audit(ctx context.Context, c store.MoveCommand) error {
	metadata := map[string]string{
		"to_state": string(c.To), "expected_version": strconv.FormatInt(c.ExpectedVersion, 10), "request_key": c.RequestKey,
	}
	if c.Reason != parcel.NoReason {
		metadata["reason"] = string(c.Reason)
	}
	return h.gate.Do(ctx, auditx.Event{
		ActorID: c.ActorID, Action: auditx.ActionParcelMove, TargetType: auditx.TargetParcel, TargetID: c.Code, Metadata: metadata,
	}, func(context.Context) error { return nil })
}

var refusals = map[error]logisticsv1.MoveRefusal{
	parcel.ErrNotFound:       logisticsv1.MoveRefusal_MOVE_REFUSAL_NOT_FOUND,
	parcel.ErrVersionChanged: logisticsv1.MoveRefusal_MOVE_REFUSAL_VERSION_CHANGED,
	parcel.ErrMoveNotAllowed: logisticsv1.MoveRefusal_MOVE_REFUSAL_MOVE_NOT_ALLOWED,
	parcel.ErrReasonRequired: logisticsv1.MoveRefusal_MOVE_REFUSAL_REASON_REQUIRED,
}

func (h *Handler) move(ctx context.Context, c store.MoveCommand) (*logisticsv1.MoveResult, error) {
	moved, err := h.store.Move(ctx, c)
	if err == nil {
		return &logisticsv1.MoveResult{Code: c.Code, Outcome: &logisticsv1.MoveResult_Parcel{Parcel: parcelWire(moved)}}, nil
	}
	for target, refusal := range refusals {
		if errors.Is(err, target) {
			return &logisticsv1.MoveResult{Code: c.Code, Outcome: &logisticsv1.MoveResult_Refusal{Refusal: refusal}}, nil
		}
	}
	return nil, h.internal(ctx, "move", err)
}

func (h *Handler) MoveParcel(ctx context.Context, req *logisticsv1.MoveParcelRequest) (*logisticsv1.MoveParcelResponse, error) {
	p, err := requireStaff(ctx, staffperm.ShipmentEdit)
	if err != nil {
		return nil, err
	}
	c, err := h.command(ctx, p.ID, req)
	if err != nil {
		return nil, err
	}
	if err := h.audit(ctx, c); err != nil {
		return nil, err
	}
	result, err := h.move(ctx, c)
	if err != nil {
		return nil, err
	}
	return &logisticsv1.MoveParcelResponse{Result: result}, nil
}

func (h *Handler) MoveParcels(ctx context.Context, req *logisticsv1.MoveParcelsRequest) (*logisticsv1.MoveParcelsResponse, error) {
	p, err := requireStaff(ctx, staffperm.ShipmentEdit)
	if err != nil {
		return nil, err
	}
	if n := len(req.GetMoves()); n == 0 || n > maxMoves {
		return nil, h.refuse(ctx, errMovesCount)
	}
	commands := make([]store.MoveCommand, 0, len(req.GetMoves()))
	for _, m := range req.GetMoves() {
		c, err := h.command(ctx, p.ID, m)
		if err != nil {
			return nil, err
		}
		commands = append(commands, c)
	}
	for _, c := range commands {
		if err := h.audit(ctx, c); err != nil {
			return nil, err
		}
	}
	resp := &logisticsv1.MoveParcelsResponse{}
	for _, c := range commands {
		result, err := h.move(ctx, c)
		if err != nil {
			return nil, err
		}
		resp.Results = append(resp.Results, result)
	}
	return resp, nil
}

func (h *Handler) GetTracking(ctx context.Context, req *logisticsv1.GetTrackingRequest) (*logisticsv1.GetTrackingResponse, error) {
	p, err := auth.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	key := req.GetCode() + req.GetOrderId()
	if key == "" || strings.ContainsRune(key, 0) {
		return nil, invalid("code or order_id is required")
	}
	var found []parcel.Parcel
	if req.GetCode() != "" {
		one, _, err := h.store.Get(ctx, req.GetCode())
		if err != nil && !errors.Is(err, parcel.ErrNotFound) {
			return nil, h.internal(ctx, "tracking", err)
		}
		if err == nil {
			found = []parcel.Parcel{one}
		}
	} else if found, err = h.store.ByOrder(ctx, req.GetOrderId()); err != nil {
		return nil, h.internal(ctx, "tracking", err)
	}
	staff := p.HasScope(staffperm.ShipmentView)
	resp := &logisticsv1.GetTrackingResponse{}
	for _, v := range found {
		if !staff && p.ID != v.BuyerID && p.ID != v.SellerID {
			continue
		}
		_, history, err := h.store.Get(ctx, v.Code)
		if err != nil {
			return nil, h.internal(ctx, "tracking", err)
		}
		resp.Parcels = append(resp.Parcels, trackingWire(v, history))
	}
	if len(resp.Parcels) == 0 {
		return nil, status.Error(codes.NotFound, "parcel not found")
	}
	return resp, nil
}
