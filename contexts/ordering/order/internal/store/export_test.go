package store

var ClosableOrdersSQL = closableOrdersSQL

var (
	StaffOrdersQuery  = staffOrdersQuery
	StaffReturnsQuery = staffReturnsQuery
)

var ClosableCancelledSQL = closableCancelledSQL

var OpenUndosSQL = openUndosSQL

var (
	UndoWorkSQL  = undoWorkSQL
	UndoCountSQL = undoCountSQL
)

var (
	LateShipmentsSQL    = lateShipmentsSQL
	VoucherUnsettledSQL = voucherUnsettledSQL
)

var InsertOrderTx = insertOrderTx

var ReportedCashSQL = reportedCashSQL

var OpenHoldsSQL = openHoldsSQL
