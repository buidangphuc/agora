package books

import (
	"math/big"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

// CommissionAmount is rateBps of base, rounded half up to whole VND.
func CommissionAmount(base int64, rateBps int64) int64 {
	if base <= 0 || rateBps <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(base), big.NewInt(rateBps))
	n.Add(n, big.NewInt(5000))
	return n.Div(n, big.NewInt(10000)).Int64()
}

// Sale is one credited order. Money of a cash sale is what the courier or seller took; it never enters the ledger.
type Sale struct {
	OrderID, SellerID              string
	Money, Xu, Voucher, Commission int64
	RateBps                        int32
	Cash                           bool
}

type Undo struct {
	ID, OrderID, SellerID                             string
	Kind                                              orderv1.UndoKind
	Channel                                           orderv1.UndoChannel
	BorneBy                                           orderv1.UndoBearer
	Before, OrderValue                                int64
	Goods, Shipping, Money, Xu, Voucher, VoucherGoods int64
	GoodsPaid, GoodsUndone                            int64
	AllGoodsUndone                                    bool
}

func batch(id string, kind Kind, sellerID, orderID, referenceID string, lines ...Line) (Batch, bool) {
	b := Batch{ID: id, Kind: kind, SellerID: sellerID, OrderID: orderID, ReferenceID: referenceID}
	for _, l := range lines {
		if l.Amount != 0 {
			b.Lines = append(b.Lines, l)
		}
	}
	return b, len(b.Lines) > 0
}

// Batch is false when there is nothing to write.
func (s Sale) Batch() (Batch, bool) {
	money, commission, kind := s.Money, s.Commission, KindSale
	if s.Cash {
		money, commission, kind = 0, 0, KindCodSale
	}
	b, ok := batch("sale:"+s.OrderID, kind, s.SellerID, s.OrderID, s.OrderID,
		Line{Seller, money + s.Xu + s.Voucher - commission},
		Line{Commission, commission},
		Line{BuyerMoney, -money},
		Line{XuCost, -s.Xu},
		Line{VoucherCost, -s.Voucher})
	b.RateBps = s.RateBps
	return b, ok
}

// CommissionBack is the part of commission that the goods of this undo give back. When vouchers paid all goods, it is all
// of it for the undo that takes back their voucher.
func (u Undo) CommissionBack(commission int64) int64 {
	if u.GoodsPaid == 0 {
		if u.VoucherGoods > 0 {
			return commission
		}
		return 0
	}
	return undocalc.Share(commission, u.GoodsUndone, u.GoodsPaid) - undocalc.Share(commission, u.GoodsUndone-u.Goods, u.GoodsPaid)
}

// Batch is false for an unpaid cancel and when there is nothing to write.
func (u Undo) Batch(commission int64) (Batch, bool) {
	switch u.Channel {
	case orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
		back := u.CommissionBack(commission)
		return u.batch("undo:"+u.ID, KindUndo,
			Line{Seller, back - u.Money - u.Xu - u.Voucher},
			Line{BuyerMoney, u.Money},
			Line{XuCost, u.Xu},
			Line{VoucherCost, u.Voucher},
			Line{Commission, -back})
	case orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH:
		return u.batch("undo:"+u.ID, KindCodUndo,
			Line{Seller, -u.Xu - u.Voucher},
			Line{XuCost, u.Xu},
			Line{VoucherCost, u.Voucher})
	default:
		return Batch{}, false
	}
}

func (u Undo) batch(id string, kind Kind, lines ...Line) (Batch, bool) {
	return batch(id, kind, u.SellerID, u.OrderID, u.ID, lines...)
}

// EndsOrder says that the seller bears this undo and that nothing of the order is left after it.
func (u Undo) EndsOrder() bool {
	return u.BorneBy == orderv1.UndoBearer_UNDO_BEARER_SELLER && u.Before+u.Goods+u.Shipping == u.OrderValue && u.AllGoodsUndone
}

func (u Undo) Compensation(cost int64) (Batch, bool) {
	return u.batch(u.ID+":compensation", KindCompensation, Line{Seller, cost}, Line{Compensation, -cost})
}

func (u Undo) CompensationCash() (Batch, bool) {
	return u.batch(u.ID+":compensation-cash", KindCompensationCash, Line{Seller, u.Money}, Line{Compensation, -u.Money})
}

func (u Undo) CompensationBack(paid int64) (Batch, bool) {
	return u.batch(u.ID+":compensation-back", KindCompensationBack, Line{Seller, -paid}, Line{Compensation, paid})
}

func PayoutBatch(payoutID, sellerID string, amount int64) Batch {
	b, _ := batch("payout:"+payoutID, KindPayout, sellerID, "", payoutID, Line{Seller, -amount}, Line{Bank, amount})
	return b
}

func PayoutBackBatch(payoutID, sellerID string, amount int64) Batch {
	b, _ := batch("payout:"+payoutID+":back", KindPayoutBack, sellerID, "", payoutID, Line{Seller, amount}, Line{Bank, -amount})
	return b
}

func PayoutUnclaimedBatch(payoutID, sellerID string, amount int64) Batch {
	b, _ := batch("payout:"+payoutID+":back", KindPayoutUnclaimed, sellerID, "", payoutID, Line{Adjustment, amount}, Line{Bank, -amount})
	return b
}

func CorrectionBatch(kind Kind, id, sellerID, orderID string, amount int64) Batch {
	against := Adjustment
	if kind == KindRepayment {
		against = Bank
	}
	b, _ := batch("adjustment:"+id, kind, sellerID, orderID, id, Line{Seller, amount}, Line{against, -amount})
	return b
}

func FeeBatch(sellerID, reference string, amount int64) Batch {
	b, _ := batch("fee:subscription:"+reference, KindFee, sellerID, "", reference, Line{Seller, -amount}, Line{Fee, amount})
	return b
}
