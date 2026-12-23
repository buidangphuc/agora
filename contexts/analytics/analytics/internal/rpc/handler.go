package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/forecaststore"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

const (
	// scopeAdmin gates the platform-wide order RPCs; it spans every seller.
	scopeAdmin = "admin"
	// defaultOrderWindow is the summary window when the caller sends none.
	defaultOrderWindow = 24 * time.Hour
	// defaultRecentOrders / maxRecentOrders bound ListRecentOrders.
	defaultRecentOrders = 10
	maxRecentOrders     = 100
)

// farFuture is the upper bound used when a request omits `to` (open-ended
// window); year 9999 comfortably covers any real occurred_at.
var farFuture = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

// Handler implements analyticsv1.AnalyticsQueryServiceServer over a Repository.
// It validates input, maps proto and domain, and delegates aggregation to the
// repository. It never writes.
type Handler struct {
	analyticsv1.UnimplementedAnalyticsQueryServiceServer
	repo       query.Repository
	forecasts  *forecaststore.Store
	logger     *slog.Logger
	errs       grpcx.ErrorTable
	thresholds TrackingThresholds
	// attributionHours is RECS_ATTRIBUTION_WINDOW_HOURS.
	attributionHours int
	now              func() time.Time

	reconcileOn    bool
	reconcileMax   float64
	reconcileGauge RatioGauge
}

// DefaultAttributionWindowHours is the documented RECS_ATTRIBUTION_WINDOW_HOURS default.
const DefaultAttributionWindowHours = 24

// Option customises a Service.
type Option func(*Handler)

// WithAttributionWindowHours sets how long after a click an add-to-cart or
// purchase is still credited to it (RECS_ATTRIBUTION_WINDOW_HOURS).
func WithAttributionWindowHours(h int) Option {
	return func(s *Handler) { s.attributionHours = h }
}

// WithClock overrides the clock the report window is measured from (tests).
func WithClock(now func() time.Time) Option {
	return func(s *Handler) { s.now = now }
}

// NewHandler builds the query handler over repo.
func NewHandler(repo query.Repository, logger *slog.Logger, opts ...Option) (*Handler, error) {
	if repo == nil {
		return nil, errors.New("rpc: repository is required")
	}
	errs, err := newErrorTable()
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &Handler{repo: repo, logger: logger, errs: errs, thresholds: DefaultTrackingThresholds, attributionHours: DefaultAttributionWindowHours, now: time.Now}
	for _, o := range opts {
		o(h)
	}
	return h, nil
}

// Register adds the handler to srv.
func Register(srv grpc.ServiceRegistrar, h *Handler) {
	analyticsv1.RegisterAnalyticsQueryServiceServer(srv, h)
}

// requireSellerAccess gates the per-seller RPCs. It runs before any other work so
// an unauthorised caller learns nothing (not even whether the repo is wired).
// Anonymous or absent principal -> Unauthenticated; the admin scope -> allowed;
// a user principal whose id equals sellerID -> allowed; anything else (another
// user, a service principal without admin) -> PermissionDenied.
func requireAdmin(ctx context.Context) error {
	_, err := auth.RequireScopes(ctx, scopeAdmin)
	return err
}

func requireSellerAccess(ctx context.Context, sellerID string) error {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return err
	}
	if p.HasScope(scopeAdmin) {
		return nil
	}
	sellerID = strings.TrimSpace(sellerID)
	if p.Type == auth.TypeUser && sellerID != "" && p.ID == sellerID {
		return nil
	}
	return status.Error(codes.PermissionDenied, "not allowed to read this seller's analytics")
}

const (
	defaultQualityWindowHours = 24
	maxQualityWindowHours     = 168

	defaultPerformanceWindowHours       = 168
	defaultSearchPerformanceWindowHours = 24
	maxSearchPerformanceWindowHours     = 168

	statusOK       = "OK"
	statusDegraded = "DEGRADED"
)

// window converts the optional request timestamps into a concrete [from, to]
// range. A missing `from` opens the lower bound (zero time); a missing `to`
// opens the upper bound (farFuture). A from > to window yields no rows, which
// each repository handles as empty/zero results.
func window(from, to *timestamppb.Timestamp) (time.Time, time.Time) {
	lo := time.Time{}
	if from != nil {
		lo = from.AsTime().UTC()
	}
	hi := farFuture
	if to != nil {
		hi = to.AsTime().UTC()
	}
	return lo, hi
}

// compile-time assertion that the servicer satisfies the generated interface.
var _ analyticsv1.AnalyticsQueryServiceServer = (*Handler)(nil)
