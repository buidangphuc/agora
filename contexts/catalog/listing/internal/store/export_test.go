package store

import "github.com/jackc/pgx/v5/pgxpool"

func PoolOf(r *PostgresListingRepository) *pgxpool.Pool { return r.pool }

func ModerationQueueSQL() []string { return []string{moderationQueueFirstSQL, moderationQueueNextSQL} }

func ReservationSweepSQL() []string { return []string{expiredReservationsSQL} }

func SellerSettleSQL() []string {
	var queries []string
	for _, block := range []string{ReasonSellerEnforcement, ReasonShopNotActive, ""} {
		for _, step := range settleSteps(block) {
			queries = append(queries, settleSQL(step))
		}
	}
	return queries
}
