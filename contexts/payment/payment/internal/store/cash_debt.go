package store

// CashDebt is one row of cash_debts.
type CashDebt struct {
	UndoID, OrderID, SellerID string
	Amount                    int64
	Closed                    bool
}
