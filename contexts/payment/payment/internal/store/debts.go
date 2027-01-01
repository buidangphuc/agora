package store

import "context"

type OpenDebt struct {
	SellerDebt
	Amount, OpenPayouts int64
}

func (c *PostgresCorrections) ListOpenDebts(ctx context.Context, after ListPosition, limit int) ([]OpenDebt, int64, error) {
	return nil, 0, nil
}

func (c *PostgresCorrections) OpenDebtOf(ctx context.Context, sellerID string) (SellerDebt, bool, error) {
	return SellerDebt{}, false, nil
}
