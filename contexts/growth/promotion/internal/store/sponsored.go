package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

// ErrAdCampaignNotFound is returned when an ad-campaign lookup misses.
var ErrAdCampaignNotFound = errors.New("ad campaign not found")

const (
	AdCampaignStatusActive = int32(promotionv1.AdCampaignStatus_AD_CAMPAIGN_STATUS_ACTIVE)
	AdCampaignStatusPaused = int32(promotionv1.AdCampaignStatus_AD_CAMPAIGN_STATUS_PAUSED)
	AdCampaignStatusEnded  = int32(promotionv1.AdCampaignStatus_AD_CAMPAIGN_STATUS_ENDED)

	AdCampaignStatusPausedBudget = int32(promotionv1.AdCampaignStatus_AD_CAMPAIGN_STATUS_PAUSED_BUDGET)
)

// AdCampaignCursor marks the last row of a page; the next page holds rows strictly
// after it in (created_at DESC, id DESC) order. A nil cursor selects the first page.
type AdCampaignCursor struct {
	CreatedAt time.Time
	ID        string
}

// ErrAdCampaignState is returned by Pause/Resume when the campaign's current state
// forbids the transition; the returned AdCampaign is the unchanged row.
var ErrAdCampaignState = errors.New("ad campaign state forbids transition")

var (
	ErrAdCampaignEnded = fmt.Errorf("%w: the campaign has ended", ErrAdCampaignState)
	ErrAdBudgetSpent   = fmt.Errorf("%w: the budget left does not pay one click", ErrAdCampaignState)
)

var AdCampaignStatuses = []int32{AdCampaignStatusActive, AdCampaignStatusPaused, AdCampaignStatusEnded, AdCampaignStatusPausedBudget}

func AdStateRefusal(c AdCampaign) error {
	if c.Status == AdCampaignStatusEnded {
		return ErrAdCampaignEnded
	}
	return refusal.With(ErrAdBudgetSpent, map[string]string{"budget": refusal.Number(c.Budget), "spent": refusal.Number(c.Spent), "bid": refusal.Number(c.Bid)})
}

func (r *PostgresAdCampaignRepository) transition(ctx context.Context, id, sellerID, guard string, args ...any) (AdCampaign, error) {
	q := `UPDATE ad_campaigns SET status = $3 WHERE id = $1 AND seller_id = $2 AND (` + guard + `) RETURNING ` + adCampaignColumns
	var c AdCampaign
	err := scanAdCampaign(r.pool.QueryRow(ctx, q, append([]any{id, sellerID}, args...)...), &c)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return AdCampaign{}, fmt.Errorf("transition ad campaign %q: %w", id, err)
	}
	err = scanAdCampaign(r.pool.QueryRow(ctx,
		`SELECT `+adCampaignColumns+` FROM ad_campaigns WHERE id = $1 AND seller_id = $2`, id, sellerID), &c)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdCampaign{}, ErrAdCampaignNotFound
	}
	if err != nil {
		return AdCampaign{}, fmt.Errorf("get ad campaign %q: %w", id, err)
	}
	return c, AdStateRefusal(c)
}

func (r *PostgresAdCampaignRepository) Pause(ctx context.Context, id, sellerID string) (AdCampaign, error) {
	return r.transition(ctx, id, sellerID, "status = ANY($4)", AdCampaignStatusPaused,
		[]int32{AdCampaignStatusActive, AdCampaignStatusPaused, AdCampaignStatusPausedBudget})
}

func (r *PostgresAdCampaignRepository) Resume(ctx context.Context, id, sellerID string) (AdCampaign, error) {
	return r.transition(ctx, id, sellerID, "status = $3 OR (status = $4 AND budget - spent >= bid)",
		AdCampaignStatusActive, AdCampaignStatusPaused)
}

const ImpressionTTL = 30 * time.Minute

var ErrImpressionNotFound = errors.New("impression token not found")

type ClickResult struct {
	ListingID string
	Charged   bool
}

type ImpressionIssue struct {
	Token      string
	CampaignID string
	ListingID  string
}

// AdCampaign is the persistence-layer view of a sponsored-listing campaign. Field
// semantics mirror platform.promotion.v1.AdCampaign; the mapping to/from the wire
// type lives in the service layer. Budget/bid are pure bookkeeping (minor units) —
// this service never moves money (AGENTS.md §7).
type AdCampaign struct {
	ID        string
	SellerID  string
	ListingID string
	Budget    int64
	Bid       int64
	Status    int32
	CreatedAt time.Time

	Spent       int64
	Impressions int64
	Clicks      int64
	CategoryID  string

	UnbilledClicks int64
}

// AdCampaignRepository is the persistence seam for sponsored ad campaigns.
type AdCampaignRepository interface {
	// Create inserts a new campaign. A blank ID is filled with a generated one; a
	// zero status defaults to active.
	Create(ctx context.Context, c AdCampaign) (AdCampaign, error)
	// GetByID looks a campaign up by surrogate id (ErrAdCampaignNotFound on miss).
	GetByID(ctx context.Context, id string) (AdCampaign, error)
	// ListBySeller returns a seller's campaigns, newest first, bounded by
	// limit/offset.
	ListBySeller(ctx context.Context, sellerID string, limit int, after *AdCampaignCursor) ([]AdCampaign, error)
	// ListActive returns the active campaigns ordered by bid descending (best bid
	// first), bounded by limit. Ties break on newest-first for a stable order.
	ListActive(ctx context.Context, now time.Time, limit int) ([]AdCampaign, error)
	Pause(ctx context.Context, id, sellerID string) (AdCampaign, error)
	Resume(ctx context.Context, id, sellerID string) (AdCampaign, error)
	ListServable(ctx context.Context, category string, now time.Time, limit int) ([]AdCampaign, error)
	IssueImpressions(ctx context.Context, issues []ImpressionIssue) error
	// RecordClick consumes token at instant now. The first click of a user per campaign
	// and Vietnam day charges the bid; an anonymous (principalID "") or repeated click is
	// counted as unbilled. The campaign's own seller changes nothing.
	RecordClick(ctx context.Context, token, principalID string, now time.Time) (ClickResult, error)
	// Ping verifies the backing store is reachable.
	Ping(ctx context.Context) error
}

// ── Postgres implementation ──

// PostgresAdCampaignRepository persists sponsored campaigns in promotion_db.
type PostgresAdCampaignRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresAdCampaignRepository(pool *pgxpool.Pool) *PostgresAdCampaignRepository {
	return &PostgresAdCampaignRepository{pool: pool}
}

func (r *PostgresAdCampaignRepository) WithTombstoneSecret(secret string) *PostgresAdCampaignRepository {
	r.tombstoneSecret = secret
	return r
}

const adCampaignColumns = `id, seller_id, listing_id, budget, bid, status, created_at, spent, impressions, clicks, category_id, unbilled_clicks`

func scanAdCampaign(row pgx.Row, c *AdCampaign) error {
	return row.Scan(&c.ID, &c.SellerID, &c.ListingID, &c.Budget, &c.Bid, &c.Status, &c.CreatedAt, &c.Spent, &c.Impressions, &c.Clicks, &c.CategoryID, &c.UnbilledClicks)
}

func (r *PostgresAdCampaignRepository) Create(ctx context.Context, c AdCampaign) (AdCampaign, error) {
	if c.ID == "" {
		c.ID = NewID()
	}
	if c.Status == 0 {
		c.Status = AdCampaignStatusActive
	}
	const q = `INSERT INTO ad_campaigns (id, seller_id, listing_id, budget, bid, status, category_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING ` + adCampaignColumns
	var out AdCampaign
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, c.SellerID); err != nil {
			return err
		}
		return scanAdCampaign(tx.QueryRow(ctx, q, c.ID, c.SellerID, c.ListingID, c.Budget, c.Bid, c.Status, c.CategoryID), &out)
	})
	if err != nil {
		return AdCampaign{}, fmt.Errorf("insert ad campaign: %w", err)
	}
	return out, nil
}

func (r *PostgresAdCampaignRepository) GetByID(ctx context.Context, id string) (AdCampaign, error) {
	const q = `SELECT ` + adCampaignColumns + ` FROM ad_campaigns WHERE id = $1`
	var c AdCampaign
	if err := scanAdCampaign(r.pool.QueryRow(ctx, q, id), &c); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdCampaign{}, ErrAdCampaignNotFound
		}
		return AdCampaign{}, fmt.Errorf("get ad campaign by id %q: %w", id, err)
	}
	return c, nil
}

func (r *PostgresAdCampaignRepository) ListBySeller(ctx context.Context, sellerID string, limit int, after *AdCampaignCursor) ([]AdCampaign, error) {
	if limit <= 0 {
		limit = 50
	}
	const q = `SELECT ` + adCampaignColumns + ` FROM ad_campaigns WHERE seller_id = $1
		AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3))
		ORDER BY created_at DESC, id DESC LIMIT $4`
	var cAt *time.Time
	var cID string
	if after != nil {
		cAt, cID = &after.CreatedAt, after.ID
	}
	rows, err := r.pool.Query(ctx, q, sellerID, cAt, cID, limit)
	if err != nil {
		return nil, fmt.Errorf("list ad campaigns: %w", err)
	}
	defer rows.Close()
	var out []AdCampaign
	for rows.Next() {
		var c AdCampaign
		if err := scanAdCampaign(rows, &c); err != nil {
			return nil, fmt.Errorf("scan ad campaign: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresAdCampaignRepository) ListActive(ctx context.Context, now time.Time, limit int) ([]AdCampaign, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT ` + adCampaignColumns + ` FROM ad_campaigns WHERE status = $1
		AND NOT ` + blockedSellerSQL("ad_campaigns.seller_id", "$2") + `
		AND NOT ` + closedShopSellerSQL("ad_campaigns.seller_id") + ` ORDER BY bid DESC, created_at DESC LIMIT $3`
	rows, err := r.pool.Query(ctx, q, AdCampaignStatusActive, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list active ad campaigns: %w", err)
	}
	defer rows.Close()
	var out []AdCampaign
	for rows.Next() {
		var c AdCampaign
		if err := scanAdCampaign(rows, &c); err != nil {
			return nil, fmt.Errorf("scan ad campaign: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresAdCampaignRepository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

func (r *PostgresAdCampaignRepository) ListServable(ctx context.Context, category string, now time.Time, limit int) ([]AdCampaign, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT ` + adCampaignColumns + ` FROM ad_campaigns
		WHERE status = $1 AND budget - spent >= bid AND ($2 = '' OR category_id = $2)
		AND NOT ` + blockedSellerSQL("ad_campaigns.seller_id", "$3") + `
		AND NOT ` + closedShopSellerSQL("ad_campaigns.seller_id") + `
		ORDER BY bid DESC, created_at ASC, id ASC LIMIT $4`
	rows, err := r.pool.Query(ctx, q, AdCampaignStatusActive, category, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list servable ad campaigns: %w", err)
	}
	defer rows.Close()
	var out []AdCampaign
	for rows.Next() {
		var c AdCampaign
		if err := scanAdCampaign(rows, &c); err != nil {
			return nil, fmt.Errorf("scan ad campaign: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresAdCampaignRepository) IssueImpressions(ctx context.Context, issues []ImpressionIssue) error {
	if len(issues) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin impressions: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, i := range issues {
		if _, err := tx.Exec(ctx, `INSERT INTO ad_impressions (token, campaign_id, listing_id, expires_at)
			VALUES ($1, $2, $3, now() + $4::interval)`, i.Token, i.CampaignID, i.ListingID, ImpressionTTL.String()); err != nil {
			return fmt.Errorf("insert ad_impressions: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE ad_campaigns SET impressions = impressions + 1 WHERE id = $1`, i.CampaignID); err != nil {
			return fmt.Errorf("count impression: %w", err)
		}
	}
	return tx.Commit(ctx)
}

func firstClickOfDay(ctx context.Context, tx pgx.Tx, campaignID, principalID string, now time.Time) (bool, error) {
	if principalID == "" {
		return false, nil
	}
	key := sha256.Sum256([]byte(campaignID + ":" + principalID))
	ct, err := tx.Exec(ctx, `INSERT INTO ad_click_days (campaign_id, day, clicker_key) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		campaignID, vntime.Day(now), hex.EncodeToString(key[:]))
	if err != nil {
		return false, fmt.Errorf("remember click day: %w", err)
	}
	return ct.RowsAffected() == 1, nil
}

func (r *PostgresAdCampaignRepository) RecordClick(ctx context.Context, token, principalID string, now time.Time) (ClickResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ClickResult{}, fmt.Errorf("begin click: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var (
		campaignID, listingID string
		expiresAt             time.Time
		clickedAt             *time.Time
	)
	err = tx.QueryRow(ctx, `SELECT campaign_id, listing_id, expires_at, clicked_at FROM ad_impressions
		WHERE token = $1 FOR UPDATE`, token).Scan(&campaignID, &listingID, &expiresAt, &clickedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClickResult{}, ErrImpressionNotFound
	}
	if err != nil {
		return ClickResult{}, fmt.Errorf("read impression: %w", err)
	}
	res := ClickResult{ListingID: listingID}
	if clickedAt != nil || now.After(expiresAt) {
		return res, nil
	}
	var sellerID string
	var budget, spent, bid int64
	var status int32
	if err := tx.QueryRow(ctx, `SELECT seller_id, budget, spent, bid, status FROM ad_campaigns
		WHERE id = $1 FOR UPDATE`, campaignID).Scan(&sellerID, &budget, &spent, &bid, &status); err != nil {
		return ClickResult{}, fmt.Errorf("lock campaign: %w", err)
	}
	if principalID != "" && principalID == sellerID {
		return res, nil
	}
	if status != AdCampaignStatusActive || budget-spent < bid {
		return res, nil
	}
	billed, err := firstClickOfDay(ctx, tx, campaignID, principalID, now)
	if err != nil {
		return ClickResult{}, err
	}
	if billed {
		newStatus := status
		if budget-spent-bid < bid {
			newStatus = AdCampaignStatusPausedBudget
		}
		_, err = tx.Exec(ctx, `UPDATE ad_campaigns SET spent = spent + $2, clicks = clicks + 1, status = $3 WHERE id = $1`,
			campaignID, bid, newStatus)
	} else {
		_, err = tx.Exec(ctx, `UPDATE ad_campaigns SET unbilled_clicks = unbilled_clicks + 1 WHERE id = $1`, campaignID)
	}
	if err != nil {
		return ClickResult{}, fmt.Errorf("count click: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE ad_impressions SET clicked_at = $2 WHERE token = $1`, token, now); err != nil {
		return ClickResult{}, fmt.Errorf("consume impression: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ClickResult{}, fmt.Errorf("commit click: %w", err)
	}
	res.Charged = billed
	return res, nil
}
