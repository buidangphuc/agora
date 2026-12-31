package edge

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// TrackingQuality mirrors GetTrackingQualityReportResponse with snake_case JSON
// names. The gateway copies it; the status and reasons are decided upstream.
// LastIngestedAt is RFC3339 or null when nothing has been ingested.
type TrackingQuality struct {
	Status            string                `json:"status"`
	Reasons           []string              `json:"reasons"`
	LastIngestedAt    *string               `json:"last_ingested_at"`
	LagP50Seconds     float64               `json:"lag_p50_seconds"`
	LagP95Seconds     float64               `json:"lag_p95_seconds"`
	DecodeFailures    int64                 `json:"decode_failures"`
	DuplicatesSkipped int64                 `json:"duplicates_skipped"`
	Types             []TrackingTypeQuality `json:"types"`
}

// TrackingTypeQuality is one event type's row of the tracking quality report.
type TrackingTypeQuality struct {
	EventType           string  `json:"event_type"`
	Events              int64   `json:"events"`
	Visitors            int64   `json:"visitors"`
	MissingListingRatio float64 `json:"missing_listing_ratio"`
	ListingScoped       bool    `json:"listing_scoped"`
}

// RecentOrder is one paid order as reported by the analytics service (minor units, no
// buyer PII). The gateway copies it; it computes nothing.
type RecentOrder struct {
	OrderID  string `json:"order_id"`
	SellerID string `json:"seller_id"`
	Total    int64  `json:"total"`
	PaidAt   string `json:"paid_at"`
}

func word[E enumtext.Enum](e E) string {
	if text := enumtext.Of(e); text != "" {
		return text
	}
	return unspecifiedWord
}

const unspecifiedWord = "unspecified"

// fillOrders copies the analytics service's admin RPC results into resp, forwarding the
// caller's principal (analytics enforces `admin` again). On any failure the
// matching fields stay null/empty — the gateway never computes or invents them.
func (h *CockpitHandler) fillOrders(ctx context.Context, header http.Header, resp *CockpitMetricsResponse) {
	if h.analytics == nil {
		return
	}
	out := h.edge.outgoing(ctx, header)

	var sum *analyticsv1.GetPlatformOrderSummaryResponse
	var list *analyticsv1.ListRecentOrdersResponse
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = h.edge.callRead(out, func(c context.Context) error {
			var e error
			sum, e = h.analytics.GetPlatformOrderSummary(c, &analyticsv1.GetPlatformOrderSummaryRequest{
				Window: durationpb.New(ordersWindow),
			})
			return e
		})
	}()
	go func() {
		defer wg.Done()
		_ = h.edge.callRead(out, func(c context.Context) error {
			var e error
			list, e = h.analytics.ListRecentOrders(c, &analyticsv1.ListRecentOrdersRequest{Limit: recentOrders})
			return e
		})
	}()
	wg.Wait()

	if sum != nil {
		n := int(sum.GetOrderCount())
		gmv := sum.GetGmv()
		resp.TotalOrders24h = &n
		resp.TotalRevenue24h = &gmv
	}
	if list != nil {
		for _, o := range list.GetOrders() {
			resp.RecentOrders = append(resp.RecentOrders, RecentOrder{
				OrderID:  o.GetOrderId(),
				SellerID: o.GetSellerId(),
				Total:    o.GetTotal(),
				PaidAt:   o.GetPaidAt().AsTime().UTC().Format(time.RFC3339),
			})
		}
	}
}

// fillTrackingQuality copies the analytics service's tracking quality report (one call,
// fixed 24h window) into resp, forwarding the caller's principal. On any error
// the section stays null.
func (h *CockpitHandler) fillTrackingQuality(ctx context.Context, header http.Header, resp *CockpitMetricsResponse) {
	if h.analytics == nil {
		return
	}
	var rep *analyticsv1.GetTrackingQualityReportResponse
	err := h.edge.callRead(h.edge.outgoing(ctx, header), func(c context.Context) error {
		var e error
		rep, e = h.analytics.GetTrackingQualityReport(c, &analyticsv1.GetTrackingQualityReportRequest{
			WindowHours: trackingQualityWindowHours,
		})
		return e
	})
	if err != nil || rep == nil {
		return
	}
	tq := &TrackingQuality{
		Status:            strings.ToUpper(word(rep.GetHealth())),
		Reasons:           make([]string, 0, len(rep.GetIssues())),
		LagP50Seconds:     rep.GetLagP50Seconds(),
		LagP95Seconds:     rep.GetLagP95Seconds(),
		DecodeFailures:    rep.GetDecodeFailures(),
		DuplicatesSkipped: rep.GetDuplicatesSkipped(),
		Types:             make([]TrackingTypeQuality, 0, len(rep.GetTypes())),
	}
	for _, issue := range rep.GetIssues() {
		tq.Reasons = append(tq.Reasons, word(issue))
	}
	if ts := rep.GetLastIngestedAt(); ts != nil {
		v := ts.AsTime().UTC().Format(time.RFC3339)
		tq.LastIngestedAt = &v
	}
	for _, t := range rep.GetTypes() {
		tq.Types = append(tq.Types, TrackingTypeQuality{
			EventType:           word(t.GetTrackedType()),
			Events:              t.GetEvents(),
			Visitors:            t.GetVisitors(),
			MissingListingRatio: t.GetMissingListingRatio(),
			ListingScoped:       t.GetListingScoped(),
		})
	}
	resp.TrackingQuality = tq
}
