package store

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// Undo is one decision of order that takes a sale back, whole or in part.
type Undo struct {
	books.Undo
	ReturnID  string
	Seq       int32
	Asked     int64
	DecidedAt time.Time
}

type UndoAsked struct {
	Undo      Undo
	Invalid   bool
	Repeated  bool
	CashState orderv1.UndoMoneyState
}

type UndoAnswer struct {
	UndoID, OrderID                 string
	Version                         int32
	State                           paymentv1.UndoBookingState
	Code                            paymentv1.UndoRefusal
	Transfer                        paymentv1.UndoTransferState
	CommissionBack, SellerNet, Late int64
	CashDone                        bool
	ChangedAt                       time.Time
}

// UndoRow is one row of payment_undos.
type UndoRow struct {
	Undo                                 Undo
	PaymentID, TransferID                string
	State                                paymentv1.UndoBookingState
	Code                                 paymentv1.UndoRefusal
	Transfer                             paymentv1.UndoTransferState
	CashState                            orderv1.UndoMoneyState
	LateMoney, CommissionBack, SellerNet int64
	Version                              int32
	ChangedAt                            time.Time
}

func (r UndoRow) Booked() bool {
	return r.State == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
}

func (r UndoRow) cashDone() bool {
	return r.CashState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
}

func (r UndoRow) Answer() UndoAnswer {
	return UndoAnswer{
		UndoID: r.Undo.ID, OrderID: r.Undo.OrderID, Version: r.Version, State: r.State, Code: r.Code, Transfer: r.Transfer,
		CommissionBack: r.CommissionBack, SellerNet: r.SellerNet, Late: r.LateMoney, CashDone: r.cashDone(), ChangedAt: r.ChangedAt,
	}
}

type SaleRecord struct {
	SellerID   string
	Commission int64
}

type LateTransfer struct {
	ID     string
	Amount int64
	State  paymentv1.UndoTransferState
}

// UndoTx is what booking an undo and crediting a sale need from a store, inside one transaction.
type UndoTx interface {
	LockOrder(orderID string) error
	LockSettledPayment(orderID string) (PaymentTransaction, bool, error)
	LockLatestPayment(orderID string) (PaymentTransaction, bool, error)
	SavePayment(t PaymentTransaction) error
	LateMoney(paymentID string) (LateTransfer, bool, error)
	RequestTransfer(t PaymentTransaction, id string, amount int64) error
	UndoRow(undoID string) (UndoRow, bool, error)
	LockUndoRow(undoID string) (UndoRow, bool, error)
	OrderUndos(orderID string) ([]UndoRow, error)
	SaveUndo(r UndoRow) error
	Sale(orderID string) (SaleRecord, bool, error)
	CashSale(orderID string) (bool, error)
	InsertCashSale(sale CodSale) (bool, error)
	LockSeller(sellerID string) error
	Write(b books.Batch) (bool, error)
	OrderBatches(orderID string) ([]books.Batch, error)
	Answer(a UndoAnswer) error
	OpenCashDebt(r UndoRow, now time.Time) error
	CloseCashDebt(undoID string, now time.Time) error
	DropCashDebt(undoID string) error
}

// ErrUndoDiffers: a booked undo came again with other parts.
var ErrUndoDiffers = errors.New("a booked undo came again with other parts")

var (
	settledPayments  = []PaymentStatus{PaymentStatusPaid, PaymentStatusRefunded, PaymentStatusPartiallyRefunded}
	voidablePayments = []PaymentStatus{PaymentStatusPending, PaymentStatusFailed}
)

const (
	transferNothing     = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND
	transferNotTaken    = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOT_COLLECTED
	transferOnItsWay    = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY
	undoBooked          = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
	undoRefused         = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED
	refusalNone         = paymentv1.UndoRefusal_UNDO_REFUSAL_UNSPECIFIED
	refusalAbovePayment = paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT
)

func finalCash(s orderv1.UndoMoneyState) bool {
	return s == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE || s == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED
}

func errUndoOfAnotherOrder(undoID string) error {
	return fmt.Errorf("%w: %s belongs to another order", ErrUndoDiffers, undoID)
}

func sameParts(a, b Undo) bool {
	return a.Undo == b.Undo && a.ReturnID == b.ReturnID && a.Seq == b.Seq && a.Asked == b.Asked
}

func emit(tx UndoTx, r UndoRow) (UndoAnswer, error) {
	a := r.Answer()
	return a, tx.Answer(a)
}

type oneBooking struct {
	UndoTx
	sale           SaleRecord
	read, credited bool
	written        []books.Batch
}

func (b *oneBooking) Sale(orderID string) (SaleRecord, bool, error) {
	if b.read {
		return b.sale, b.credited, nil
	}
	sale, credited, err := b.UndoTx.Sale(orderID)
	b.sale, b.credited, b.read = sale, credited, err == nil
	return sale, credited, err
}

func (b *oneBooking) Write(batch books.Batch) (bool, error) {
	written, err := b.UndoTx.Write(batch)
	if written {
		b.written = append(b.written, batch)
	}
	return written, err
}

// BookUndoIn books or refuses one undo and answers it.
func BookUndoIn(tx UndoTx, in UndoAsked, now time.Time) (UndoAnswer, error) {
	u := in.Undo
	if err := tx.LockOrder(u.OrderID); err != nil {
		return UndoAnswer{}, err
	}
	row, found, err := tx.UndoRow(u.ID)
	if err != nil {
		return UndoAnswer{}, err
	}
	if found && row.Booked() {
		if row, _, err = tx.LockUndoRow(u.ID); err != nil {
			return UndoAnswer{}, err
		}
		if !sameParts(row.Undo, u) {
			return UndoAnswer{}, fmt.Errorf("%w: %s", ErrUndoDiffers, u.ID)
		}
		changed, err := storeCash(tx, &row, in.CashState, now)
		if err != nil {
			return UndoAnswer{}, err
		}
		if changed && row.Undo.BorneBy == orderv1.UndoBearer_UNDO_BEARER_AGORA && row.cashDone() {
			row.Version++
			if err := tx.SaveUndo(row); err != nil {
				return UndoAnswer{}, err
			}
		}
		if err := SetCashDebt(tx, row, in.CashState, now); err != nil {
			return UndoAnswer{}, err
		}
		return emit(tx, row)
	}
	next := UndoRow{Undo: u, Version: 1, State: undoBooked, CashState: row.CashState, ChangedAt: now}
	if found {
		next.Version = row.Version + 1
	}
	if next.CashState == 0 && finalCash(in.CashState) {
		next.CashState = in.CashState
	}
	booking := &oneBooking{UndoTx: tx}
	code := paymentv1.UndoRefusal_UNDO_REFUSAL_INVALID_UNDO
	if !in.Invalid {
		if code, err = moveMoney(booking, &next); err != nil {
			return UndoAnswer{}, err
		}
	}
	if code != refusalNone {
		next = UndoRow{Undo: u, Version: next.Version, State: undoRefused, Code: code, CashState: next.CashState, ChangedAt: now}
	} else if err := bookLines(booking, &next); err != nil {
		return UndoAnswer{}, err
	}
	if err := tx.SaveUndo(next); err != nil {
		return UndoAnswer{}, err
	}
	if found && next.Booked() && !owesCash(u) {
		if err := tx.LockSeller(u.SellerID); err != nil {
			return UndoAnswer{}, err
		}
		if err := tx.DropCashDebt(u.ID); err != nil {
			return UndoAnswer{}, err
		}
	}
	if err := SetCashDebt(tx, next, in.CashState, now); err != nil {
		return UndoAnswer{}, err
	}
	return emit(tx, next)
}

func bookLines(tx *oneBooking, r *UndoRow) error {
	u := r.Undo.Undo
	var commission int64
	credited := false
	switch u.Channel {
	case orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
		sale, ok, err := tx.Sale(u.OrderID)
		if err != nil {
			return err
		}
		commission, credited = sale.Commission, ok
	case orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH:
		ok, err := tx.CashSale(u.OrderID)
		if err != nil {
			return err
		}
		credited = ok
	}
	lost := u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE && u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL &&
		u.BorneBy == orderv1.UndoBearer_UNDO_BEARER_AGORA
	if !credited && !lost {
		return nil
	}
	if err := tx.LockSeller(u.SellerID); err != nil {
		return err
	}
	if lost {
		if c, ok := u.Compensation(u.Goods + u.VoucherGoods); ok {
			if _, err := tx.Write(c); err != nil {
				return err
			}
		}
	} else {
		rows, err := tx.OrderUndos(u.OrderID)
		if err != nil {
			return err
		}
		if err := bookBatches(tx, commission, rows, u, r.cashDone()); err != nil {
			return err
		}
		if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER {
			r.CommissionBack = u.CommissionBack(commission)
		}
	}
	r.SellerNet = sellerNet(tx.written, u.ID)
	return nil
}

func moveMoney(tx UndoTx, r *UndoRow) (paymentv1.UndoRefusal, error) {
	switch r.Undo.Channel {
	case orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
		return refundPayment(tx, r)
	case orderv1.UndoChannel_UNDO_CHANNEL_NONE:
		return closeUnpaid(tx, r)
	default:
		return refusalNone, nil
	}
}

func transfer(tx UndoTx, t PaymentTransaction, id string, amount int64) (paymentv1.UndoRefusal, error) {
	if t.SettledProvider == "" {
		return paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT, nil
	}
	err := tx.RequestTransfer(t, id, amount)
	if errors.Is(err, ErrRefundAboveReceipt) {
		return paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT, nil
	}
	return refusalNone, err
}

func refundPayment(tx UndoTx, r *UndoRow) (paymentv1.UndoRefusal, error) {
	u := r.Undo.Undo
	t, ok, err := tx.LockSettledPayment(u.OrderID)
	if err != nil {
		return refusalNone, err
	}
	if !ok {
		return paymentv1.UndoRefusal_UNDO_REFUSAL_NO_SETTLED_PAYMENT, nil
	}
	sale, credited, err := tx.Sale(u.OrderID)
	if err != nil {
		return refusalNone, err
	}
	switch {
	case t.Value() != u.OrderValue || (credited && sale.SellerID != u.SellerID):
		return paymentv1.UndoRefusal_UNDO_REFUSAL_SALE_MISMATCH, nil
	case u.Money > t.Amount-t.RefundedAmount || u.Xu > t.XuAmount-t.RefundedXu:
		return refusalAbovePayment, nil
	}
	r.PaymentID, r.Transfer = t.ID, transferNothing
	if u.Money > 0 {
		code, err := transfer(tx, t, u.ID, u.Money)
		if err != nil || code != refusalNone {
			return code, err
		}
		r.TransferID, r.Transfer = u.ID, transferOnItsWay
	}
	t.RefundedAmount += u.Money
	t.RefundedXu += u.Xu
	closes := t.Value() > 0 || u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL || u.AllGoodsUndone
	switch {
	case t.RefundedValue() >= t.Value() && closes:
		t.Status = PaymentStatusRefunded
	case t.RefundedValue() > 0:
		t.Status = PaymentStatusPartiallyRefunded
	}
	return refusalNone, tx.SavePayment(t)
}

func closeUnpaid(tx UndoTx, r *UndoRow) (paymentv1.UndoRefusal, error) {
	u := r.Undo.Undo
	r.Transfer = transferNotTaken
	if u.Money == 0 {
		r.Transfer = transferNothing
	}
	t, ok, err := tx.LockLatestPayment(u.OrderID)
	if err != nil || !ok {
		return refusalNone, err
	}
	switch t.Status {
	case PaymentStatusPending, PaymentStatusFailed:
		t.Status = PaymentStatusCancelled
		return refusalNone, tx.SavePayment(t)
	case PaymentStatusCancelled:
		late, ok, err := tx.LateMoney(t.ID)
		if err != nil || !ok {
			return refusalNone, err
		}
		r.PaymentID, r.TransferID, r.LateMoney, r.Transfer = t.ID, late.ID, late.Amount, late.State
		return refusalNone, nil
	case PaymentStatusPaid:
		r.PaymentID, r.Transfer = t.ID, transferNothing
		if t.Amount > 0 {
			code, err := transfer(tx, t, u.ID, t.Amount)
			if err != nil || code != refusalNone {
				return code, err
			}
			r.TransferID, r.Transfer, r.LateMoney = u.ID, transferOnItsWay, t.Amount
		}
		t.Status, t.RefundedAmount, t.RefundedXu = PaymentStatusRefunded, t.Amount, t.XuAmount
		return refusalNone, tx.SavePayment(t)
	default:
		r.Transfer = transferNotTaken
		return refusalNone, nil
	}
}

func storeCash(tx UndoTx, r *UndoRow, state orderv1.UndoMoneyState, now time.Time) (bool, error) {
	if r.CashState != 0 || !finalCash(state) {
		return false, nil
	}
	r.CashState, r.ChangedAt = state, now
	u := r.Undo.Undo
	if r.Booked() && r.cashDone() && u.BorneBy == orderv1.UndoBearer_UNDO_BEARER_AGORA {
		credited, err := tx.CashSale(u.OrderID)
		if err != nil {
			return false, err
		}
		if credited {
			if err := tx.LockSeller(u.SellerID); err != nil {
				return false, err
			}
			rows, err := tx.OrderUndos(u.OrderID)
			if err != nil {
				return false, err
			}
			if u.Kind != orderv1.UndoKind_UNDO_KIND_GOODWILL || !ended(rows, u.ID) {
				if err := payCash(tx, u); err != nil {
					return false, err
				}
			}
			batches, err := tx.OrderBatches(u.OrderID)
			if err != nil {
				return false, err
			}
			r.SellerNet = sellerNet(batches, u.ID)
		}
	}
	return true, tx.SaveUndo(*r)
}

// MoveCashIn stores the end of the cash of an undo; an undo that payment has not seen is left to its repeat.
func MoveCashIn(tx UndoTx, undoID string, state orderv1.UndoMoneyState, now time.Time) error {
	row, found, err := tx.UndoRow(undoID)
	if err != nil || !found {
		return err
	}
	if err := tx.LockOrder(row.Undo.OrderID); err != nil {
		return err
	}
	lock := tx.UndoRow
	if row.Booked() {
		lock = tx.LockUndoRow
	}
	if row, _, err = lock(undoID); err != nil {
		return err
	}
	changed, err := storeCash(tx, &row, state, now)
	if err != nil {
		return err
	}
	if err := SetCashDebt(tx, row, state, now); err != nil {
		return err
	}
	if !changed || !row.Booked() || !row.cashDone() || row.Undo.BorneBy != orderv1.UndoBearer_UNDO_BEARER_AGORA {
		return err
	}
	row.Version++
	if err := tx.SaveUndo(row); err != nil {
		return err
	}
	_, err = emit(tx, row)
	return err
}

func settleUndos(tx UndoTx, orderID string, commission int64, rows []UndoRow, now time.Time) (bool, error) {
	booked := false
	for i := range rows {
		r := &rows[i]
		u := r.Undo.Undo
		if !r.Booked() || u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE {
			continue
		}
		if err := bookBatches(tx, commission, rows, u, r.cashDone()); err != nil {
			return false, err
		}
		batches, err := tx.OrderBatches(orderID)
		if err != nil {
			return false, err
		}
		var back int64
		if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER {
			back = u.CommissionBack(commission)
		}
		net := sellerNet(batches, u.ID)
		booked = true
		if back == r.CommissionBack && net == r.SellerNet {
			continue
		}
		r.CommissionBack, r.SellerNet, r.Version, r.ChangedAt = back, net, r.Version+1, now
		if err := tx.SaveUndo(*r); err != nil {
			return false, err
		}
		if _, err := emit(tx, *r); err != nil {
			return false, err
		}
	}
	return booked, nil
}

// CreditSaleIn credits the sale of a paid order once, with the undos that came before it.
func CreditSaleIn(tx UndoTx, orderID, sellerID string, c Commissionable, now time.Time) (CreditResult, error) {
	if err := tx.LockOrder(orderID); err != nil {
		return CreditResult{}, err
	}
	stored, credited, err := tx.Sale(orderID)
	if err != nil {
		return CreditResult{}, err
	}
	t, ok, err := tx.LockSettledPayment(orderID)
	if err != nil {
		return CreditResult{}, err
	}
	if !ok {
		return CreditResult{}, ErrNotSettled
	}
	res := CreditResult{Transaction: t}
	if credited {
		if stored.SellerID != sellerID {
			return CreditResult{}, fmt.Errorf("%w: sale:%s", books.ErrBatchConflict, orderID)
		}
		return res, nil
	}
	if t.Amount < 0 {
		return CreditResult{}, ErrInvalidAmount
	}
	rows, err := tx.OrderUndos(orderID)
	if err != nil {
		return CreditResult{}, err
	}
	if err := tx.LockSeller(sellerID); err != nil {
		return CreditResult{}, err
	}
	sale := books.Sale{OrderID: orderID, SellerID: sellerID, Money: t.Amount, Xu: t.XuAmount}
	if c.OK {
		commission, rate := c.commission()
		if rate < 0 || rate > math.MaxInt32 {
			return CreditResult{}, ErrInvalidAmount
		}
		sale.Voucher, sale.Commission, sale.RateBps = c.PlatformDiscount, commission, int32(rate)
	}
	batch, ok := sale.Batch()
	if !ok {
		return res, nil
	}
	if res.Credited, err = tx.Write(batch); err != nil || !res.Credited {
		return res, err
	}
	res.Credit = LedgerEntry{
		SellerID: sellerID, Type: LedgerTypeOrderSettlement, Amount: c.creditAmount(t.Value()),
		Status: LedgerStatusCompleted, ReferenceID: orderID,
	}
	res.Deducted, err = settleUndos(tx, orderID, sale.Commission, rows, now)
	return res, err
}

// CreditCashIn records a completed cash order once and books the platform share with the undos that came before it.
func CreditCashIn(tx UndoTx, sale CodSale, now time.Time) error {
	if err := tx.LockOrder(sale.OrderID); err != nil {
		return err
	}
	rows, err := tx.OrderUndos(sale.OrderID)
	if err != nil {
		return err
	}
	if err := tx.LockSeller(sale.SellerID); err != nil {
		return err
	}
	inserted, err := tx.InsertCashSale(sale)
	if err != nil || !inserted {
		return err
	}
	batch, ok := books.Sale{OrderID: sale.OrderID, SellerID: sale.SellerID, Xu: sale.Xu, Voucher: sale.Voucher, Cash: true}.Batch()
	if ok {
		if _, err := tx.Write(batch); err != nil {
			return err
		}
	}
	_, err = settleUndos(tx, sale.OrderID, 0, rows, now)
	return err
}
