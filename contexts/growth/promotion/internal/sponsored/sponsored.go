package sponsored

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/rpc/code"
	rpcstatus "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/listing"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const defaultPageSize = 50

var ErrInvalidAdCampaign = errors.New("invalid ad campaign")

var (
	ErrBidTooLow      = fmt.Errorf("%w: the bid is below the minimum", ErrInvalidAdCampaign)
	ErrBidTooHigh     = fmt.Errorf("%w: the bid is above the maximum", ErrInvalidAdCampaign)
	ErrBudgetTooHigh  = fmt.Errorf("%w: the budget is above the maximum", ErrInvalidAdCampaign)
	ErrBudgetBelowBid = fmt.Errorf("%w: the budget is below the bid", ErrInvalidAdCampaign)
)

type Limits struct {
	MinBid    int64
	MaxBid    int64
	MaxBudget int64
}

func (s *Service) Limits() Limits {
	return Limits{MinBid: s.minBid, MaxBid: s.maxBid, MaxBudget: s.maxBudget}
}

func (s *Service) checkAmounts(budget, bid int64) error {
	switch {
	case bid < s.minBid:
		return refusal.With(ErrBidTooLow, map[string]string{"min_bid": refusal.Number(s.minBid)})
	case bid > s.maxBid:
		return refusal.With(ErrBidTooHigh, map[string]string{"max_bid": refusal.Number(s.maxBid)})
	case budget > s.maxBudget:
		return refusal.With(ErrBudgetTooHigh, map[string]string{"max_budget": refusal.Number(s.maxBudget)})
	case budget < bid:
		return refusal.With(ErrBudgetBelowBid, map[string]string{"bid": refusal.Number(bid)})
	}
	return nil
}

type Service struct {
	repo      store.AdCampaignRepository
	listings  listing.Getter
	logger    *slog.Logger
	maxBid    int64
	minBid    int64
	maxBudget int64
	now       func() time.Time
}

// Default ceilings (minor units) used when none are configured; they match the
// MAX_AD_BID / MAX_AD_BUDGET config defaults.
const (
	DefaultMaxAdBid    int64 = 1_000_000
	DefaultMaxAdBudget int64 = 1_000_000_000
)

func New(repo store.AdCampaignRepository, listings listing.Getter, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repo: repo, listings: listings, logger: logger, maxBid: DefaultMaxAdBid, maxBudget: DefaultMaxAdBudget, minBid: DefaultMinAdBid, now: time.Now}
}

// WithLimits sets the bid and budget ceilings. A non-positive value keeps the
// default, so a zero-value config can never mean "unbounded".
func (s *Service) WithLimits(maxBid, maxBudget int64) *Service {
	if maxBid > 0 {
		s.maxBid = maxBid
	}
	if maxBudget > 0 {
		s.maxBudget = maxBudget
	}
	return s
}

// CreateAdCampaignParams is the validated input for CreateAdCampaign. SellerID is
// bound by the caller from the authenticated seller principal — the wire request
// carries no seller_id.
type CreateAdCampaignParams struct {
	SellerID  string
	ListingID string
	Budget    int64
	Bid       int64
}

// CreateAdCampaign records a sponsored campaign for a seller (MOCK — no charge).
// It validates the listing id and non-negative budget/bid within the configured
// maxima, requires the caller to own the listing, then persists an active
// campaign. Ownership errors are gRPC status errors (PermissionDenied, Unavailable).
func (s *Service) CreateAdCampaign(ctx context.Context, p CreateAdCampaignParams) (store.AdCampaign, error) {
	if strings.TrimSpace(p.SellerID) == "" {
		return store.AdCampaign{}, ErrInvalidAdCampaign
	}
	if strings.TrimSpace(p.ListingID) == "" {
		return store.AdCampaign{}, ErrInvalidAdCampaign
	}
	if err := s.checkAmounts(p.Budget, p.Bid); err != nil {
		return store.AdCampaign{}, err
	}
	listingID := strings.TrimSpace(p.ListingID)
	sellerID := strings.TrimSpace(p.SellerID)
	l, err := listing.Get(ctx, s.listings, s.logger, listingID)
	if err != nil {
		return store.AdCampaign{}, err
	}
	if err := listing.CheckOwner(l, p.SellerID); err != nil {
		return store.AdCampaign{}, err
	}
	return s.repo.Create(ctx, store.AdCampaign{
		SellerID:   sellerID,
		ListingID:  listingID,
		Budget:     p.Budget,
		Bid:        p.Bid,
		Status:     store.AdCampaignStatusActive,
		CategoryID: l.GetCategoryId(),
	})
}

const DefaultMinAdBid int64 = 500

var (
	placementSearch = enumtext.Of(promotionv1.AdPlacement_AD_PLACEMENT_SEARCH)
	placementHome   = enumtext.Of(promotionv1.AdPlacement_AD_PLACEMENT_HOME)
)

const (
	defaultSlotLimit = 2
	maxSlotLimit     = 4
	servableFetch    = 200
)

type SlotsParams struct {
	ContextStr string
	Placement  string
	CategoryID string
	Limit      int32
}

type Slot struct {
	ListingID  string
	CampaignID string
	Token      string
}

type SlotsResult struct {
	ListingIDs []string
	Slots      []Slot
}

func (s *Service) WithMinBid(minBid int64) *Service {
	if minBid > 0 {
		s.minBid = minBid
	}
	return s
}

func (s *Service) ListSponsoredSlots(ctx context.Context, p SlotsParams) (SlotsResult, error) {
	switch p.Placement {
	case "":
		return s.legacySlots(ctx)
	case placementSearch, placementHome:
	default:
		return SlotsResult{}, ErrInvalidAdCampaign
	}
	limit := int(p.Limit)
	if limit < 0 || limit > maxSlotLimit {
		return SlotsResult{}, ErrInvalidAdCampaign
	}
	if limit == 0 {
		limit = defaultSlotLimit
	}
	category := ""
	if p.Placement == placementSearch {
		category = strings.TrimSpace(p.CategoryID)
		if category == "" {
			return SlotsResult{}, nil
		}
	}
	rows, err := s.repo.ListServable(ctx, category, s.now(), servableFetch)
	if err != nil {
		return SlotsResult{}, errSlotsUnavailable()
	}
	seen := map[string]bool{}
	var slots []Slot
	var issues []store.ImpressionIssue
	for _, c := range rows {
		if len(slots) == limit {
			break
		}
		if seen[c.ListingID] {
			continue
		}
		seen[c.ListingID] = true
		token, err := newToken()
		if err != nil {
			return SlotsResult{}, errSlotsUnavailable()
		}
		slots = append(slots, Slot{ListingID: c.ListingID, CampaignID: c.ID, Token: token})
		issues = append(issues, store.ImpressionIssue{Token: token, CampaignID: c.ID, ListingID: c.ListingID})
	}
	if len(slots) == 0 {
		return SlotsResult{}, nil
	}
	if err := s.repo.IssueImpressions(ctx, issues); err != nil {
		s.logger.WarnContext(ctx, "issue ad impressions failed", "err", err)
		return SlotsResult{}, errSlotsUnavailable()
	}
	return SlotsResult{Slots: slots}, nil
}

func (s *Service) legacySlots(ctx context.Context) (SlotsResult, error) {
	rows, err := s.repo.ListActive(ctx, s.now(), servableFetch)
	if err != nil {
		return SlotsResult{}, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, c := range rows {
		if seen[c.ListingID] {
			continue
		}
		seen[c.ListingID] = true
		ids = append(ids, c.ListingID)
		if len(ids) == defaultPageSize {
			break
		}
	}
	return SlotsResult{ListingIDs: ids}, nil
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func errSlotsUnavailable() error {
	return status.ErrorProto(&rpcstatus.Status{Code: int32(code.Code_UNAVAILABLE), Message: "sponsored slots unavailable"})
}

type RecordClickParams struct {
	Token       string
	PrincipalID string
}

type ClickResult struct {
	ListingID string
	Charged   bool
}

func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *Service) RecordAdClick(ctx context.Context, p RecordClickParams) (ClickResult, error) {
	if strings.TrimSpace(p.Token) == "" {
		return ClickResult{}, ErrInvalidAdCampaign
	}
	res, err := s.repo.RecordClick(ctx, p.Token, p.PrincipalID, s.now())
	if err != nil {
		if errors.Is(err, store.ErrImpressionNotFound) {
			return ClickResult{}, err
		}
		s.logger.WarnContext(ctx, "record ad click failed", "err", err)
		return ClickResult{}, errSlotsUnavailable()
	}
	return ClickResult{ListingID: res.ListingID, Charged: res.Charged}, nil
}

type ListMyAdCampaignsParams struct {
	SellerID string
	PageSize int32
	Cursor   string
}

type ListMyAdCampaignsResult struct {
	Campaigns  []store.AdCampaign
	NextCursor string
}

const maxPageSize = 100

func encodeCursor(c store.AdCampaign) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.CreatedAt.UnixNano(), 10) + "|" + c.ID))
}

func decodeCursor(s string) (*store.AdCampaignCursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrInvalidAdCampaign
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok || id == "" {
		return nil, ErrInvalidAdCampaign
	}
	n, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, ErrInvalidAdCampaign
	}
	return &store.AdCampaignCursor{CreatedAt: time.Unix(0, n).UTC(), ID: id}, nil
}

func (s *Service) ListMyAdCampaigns(ctx context.Context, p ListMyAdCampaignsParams) (ListMyAdCampaignsResult, error) {
	limit := int(p.PageSize)
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	after, err := decodeCursor(p.Cursor)
	if err != nil {
		return ListMyAdCampaignsResult{}, err
	}
	rows, err := s.repo.ListBySeller(ctx, p.SellerID, limit+1, after)
	if err != nil {
		return ListMyAdCampaignsResult{}, err
	}
	res := ListMyAdCampaignsResult{Campaigns: rows}
	if len(rows) > limit {
		res.Campaigns = rows[:limit]
		res.NextCursor = encodeCursor(rows[limit-1])
	}
	return res, nil
}

func (s *Service) PauseAdCampaign(ctx context.Context, sellerID, id string) (store.AdCampaign, error) {
	return s.repo.Pause(ctx, id, sellerID)
}

func (s *Service) ResumeAdCampaign(ctx context.Context, sellerID, id string) (store.AdCampaign, error) {
	return s.repo.Resume(ctx, id, sellerID)
}
