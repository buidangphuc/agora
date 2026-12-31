package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

// ErrPlanNotFound is returned when a plan lookup misses.
var ErrPlanNotFound = errors.New("plan not found")

// ErrSubscriptionNotFound is returned when a seller has no (active) subscription.
var ErrSubscriptionNotFound = errors.New("subscription not found")

const (
	PlanTierFree    = int32(promotionv1.PlanTier_PLAN_TIER_FREE)
	PlanTierPro     = int32(promotionv1.PlanTier_PLAN_TIER_PRO)
	PlanTierPremium = int32(promotionv1.PlanTier_PLAN_TIER_PREMIUM)
)

// Subscription status values, stored as text in seller_subscriptions.status and
// mapped to platform.promotion.v1.SubscriptionStatus in the service layer.
const (
	SubscriptionStatusActive    = "active"
	SubscriptionStatusExpired   = "expired"
	SubscriptionStatusCancelled = "cancelled"
)

// Analytics levels of a plan: the enumtext form of platform.promotion.v1.PlanAnalytics.
const (
	PlanAnalyticsBasic    = "basic"
	PlanAnalyticsAdvanced = "advanced"
)

// PlanAllowance is how many of something a plan allows; Count is 0 when Unlimited.
type PlanAllowance struct {
	Unlimited bool  `json:"unlimited"`
	Count     int64 `json:"count"`
}

// PlanLimits is the limits column of subscription_plans.
type PlanLimits struct {
	MaxListings      PlanAllowance `json:"max_listings"`
	FeaturedListings PlanAllowance `json:"featured_listings"`
	Analytics        string        `json:"analytics"`
	PrioritySupport  bool          `json:"priority_support"`
}

// Plan is the persistence-layer view of a subscription plan (reference data).
// Field semantics mirror platform.promotion.v1.Plan plus the entitlement limits
// surfaced by GetEntitlements.
type Plan struct {
	ID       string
	Tier     int32
	Price    int64    // minor units per billing period
	TermDays int32    // billing term length in days
	Features []string // human-readable bullets (Vietnamese copy)
	Limits   PlanLimits
}

// SellerSubscription is the persistence-layer view of a seller's subscription.
// Tier is denormalized from the plan on read (join) for convenience; the table
// itself stores only seller_id, plan_id, status, created_at.
type SellerSubscription struct {
	ID        string
	SellerID  string
	PlanID    string
	Tier      int32
	Status    string
	CreatedAt time.Time

	CurrentPeriodStart time.Time
	CurrentPeriodEnd   time.Time
	AutoRenew          bool
	PendingPlanID      string
	PeriodSeq          int64
}

// DefaultPlans is the canonical FREE/PRO/PREMIUM catalog. It is the single source
// of truth shared by the in-memory repository (seeded in its constructor) and the
// SQL seed in the initial migration — keep the two in sync. Money stays mock: prices are
// display-only minor units, this service never charges (AGENTS.md §7).
func DefaultPlans() []Plan {
	return []Plan{
		{
			ID:       "plan_free",
			Tier:     PlanTierFree,
			Price:    0,
			TermDays: 30,
			Features: []string{
				"Đăng tối đa 10 tin",
				"Thống kê cơ bản",
			},
			Limits: PlanLimits{
				MaxListings:      PlanAllowance{Count: 10},
				FeaturedListings: PlanAllowance{Count: 0},
				Analytics:        PlanAnalyticsBasic,
			},
		},
		{
			ID:       "plan_pro",
			Tier:     PlanTierPro,
			Price:    199000,
			TermDays: 30,
			Features: []string{
				"Đăng tối đa 100 tin",
				"5 tin nổi bật mỗi tháng",
				"Thống kê nâng cao",
			},
			Limits: PlanLimits{
				MaxListings:      PlanAllowance{Count: 100},
				FeaturedListings: PlanAllowance{Count: 5},
				Analytics:        PlanAnalyticsAdvanced,
			},
		},
		{
			ID:       "plan_premium",
			Tier:     PlanTierPremium,
			Price:    499000,
			TermDays: 30,
			Features: []string{
				"Đăng tin không giới hạn",
				"50 tin nổi bật mỗi tháng",
				"Thống kê nâng cao",
				"Hỗ trợ ưu tiên",
			},
			Limits: PlanLimits{
				MaxListings:      PlanAllowance{Unlimited: true},
				FeaturedListings: PlanAllowance{Count: 50},
				Analytics:        PlanAnalyticsAdvanced,
				PrioritySupport:  true,
			},
		},
	}
}

// FreePlan returns the default FREE plan — the fallback entitlement for a seller
// with no active subscription.
func FreePlan() Plan {
	for _, p := range DefaultPlans() {
		if p.Tier == PlanTierFree {
			return p
		}
	}
	return Plan{ID: "plan_free", Tier: PlanTierFree}
}

// SubscriptionRepository is the persistence seam for subscription plans and
// seller subscriptions.
type SubscriptionRepository interface {
	// ListPlans returns the plan catalog ordered by tier (FREE, PRO, PREMIUM).
	ListPlans(ctx context.Context) ([]Plan, error)
	// GetPlanByID looks a plan up by id (ErrPlanNotFound on miss).
	GetPlanByID(ctx context.Context, id string) (Plan, error)
	// UpsertSubscription records a seller's subscription. A seller has at most one
	// row: subscribing again replaces the existing plan (idempotent per seller).
	UpsertSubscription(ctx context.Context, sub SellerSubscription) (SellerSubscription, error)
	// GetActiveSubscriptionBySeller returns a seller's active subscription with the
	// plan tier denormalized in (ErrSubscriptionNotFound when the seller has none).
	GetActiveSubscriptionBySeller(ctx context.Context, sellerID string) (SellerSubscription, error)
	// Ping verifies the backing store is reachable.
	Ping(ctx context.Context) error
}

// ── Postgres implementation ──

// PostgresSubscriptionRepository persists subscriptions in promotion_db. Plans are
// read-only reference data seeded by the initial migration.
type PostgresSubscriptionRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresSubscriptionRepository(pool *pgxpool.Pool) *PostgresSubscriptionRepository {
	return &PostgresSubscriptionRepository{pool: pool}
}

func (r *PostgresSubscriptionRepository) WithTombstoneSecret(secret string) *PostgresSubscriptionRepository {
	r.tombstoneSecret = secret
	return r
}

func scanPlan(row pgx.Row, p *Plan) error {
	p.Limits = PlanLimits{}
	return row.Scan(&p.ID, &p.Tier, &p.Price, &p.TermDays, &p.Features, &p.Limits)
}

func (r *PostgresSubscriptionRepository) ListPlans(ctx context.Context) ([]Plan, error) {
	const q = `SELECT id, tier, price, term_days, features, limits FROM subscription_plans ORDER BY tier ASC`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()
	var out []Plan
	for rows.Next() {
		var p Plan
		if err := scanPlan(rows, &p); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PostgresSubscriptionRepository) GetPlanByID(ctx context.Context, id string) (Plan, error) {
	const q = `SELECT id, tier, price, term_days, features, limits FROM subscription_plans WHERE id = $1`
	var p Plan
	if err := scanPlan(r.pool.QueryRow(ctx, q, id), &p); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Plan{}, ErrPlanNotFound
		}
		return Plan{}, fmt.Errorf("get plan by id %q: %w", id, err)
	}
	return p, nil
}

func (r *PostgresSubscriptionRepository) UpsertSubscription(ctx context.Context, sub SellerSubscription) (SellerSubscription, error) {
	if sub.ID == "" {
		sub.ID = NewID()
	}
	if sub.Status == "" {
		sub.Status = SubscriptionStatusActive
	}
	// One subscription per seller: replace plan/status on conflict, keeping the
	// original id and created_at.
	const q = `INSERT INTO seller_subscriptions (id, seller_id, plan_id, status)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (seller_id) DO UPDATE SET plan_id = EXCLUDED.plan_id, status = EXCLUDED.status
		RETURNING id, seller_id, plan_id, status, created_at`
	var out SellerSubscription
	if err := r.pool.QueryRow(ctx, q, sub.ID, sub.SellerID, sub.PlanID, sub.Status).Scan(
		&out.ID, &out.SellerID, &out.PlanID, &out.Status, &out.CreatedAt,
	); err != nil {
		return SellerSubscription{}, fmt.Errorf("upsert subscription: %w", err)
	}
	return out, nil
}

const subscriptionCols = `s.id, s.seller_id, s.plan_id, p.tier, s.status, s.created_at,
	s.current_period_start, s.current_period_end, s.auto_renew, s.pending_plan_id, s.period_seq`

func scanSubscription(row pgx.Row, out *SellerSubscription) error {
	var start, end *time.Time
	var pending *string
	if err := row.Scan(&out.ID, &out.SellerID, &out.PlanID, &out.Tier, &out.Status, &out.CreatedAt,
		&start, &end, &out.AutoRenew, &pending, &out.PeriodSeq); err != nil {
		return err
	}
	out.CurrentPeriodStart, out.CurrentPeriodEnd, out.PendingPlanID = time.Time{}, time.Time{}, ""
	if start != nil {
		out.CurrentPeriodStart = *start
	}
	if end != nil {
		out.CurrentPeriodEnd = *end
	}
	if pending != nil {
		out.PendingPlanID = *pending
	}
	return nil
}

func (r *PostgresSubscriptionRepository) GetActiveSubscriptionBySeller(ctx context.Context, sellerID string) (SellerSubscription, error) {
	q := `SELECT ` + subscriptionCols + `
		FROM seller_subscriptions s
		JOIN subscription_plans p ON p.id = s.plan_id
		WHERE s.seller_id = $1 AND s.status = $2`
	var out SellerSubscription
	if err := scanSubscription(r.pool.QueryRow(ctx, q, sellerID, SubscriptionStatusActive), &out); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SellerSubscription{}, ErrSubscriptionNotFound
		}
		return SellerSubscription{}, fmt.Errorf("get subscription of a seller: %w", err)
	}
	return out, nil
}

func (r *PostgresSubscriptionRepository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}
