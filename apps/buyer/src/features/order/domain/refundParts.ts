export interface RefundParts {
  money: number;
  xu: number;
}

const number = new Intl.NumberFormat("vi-VN");

/** The parts of a first refund of `amount`, in the proportion the order was paid. */
export function splitRefund(paid: RefundParts, amount: number): RefundParts {
  const value = paid.money + paid.xu;
  if (!(amount > 0) || value <= 0) return { money: 0, xu: 0 };
  const refunded = Math.min(Math.floor(amount), value);
  const xu = Number((BigInt(paid.xu) * BigInt(refunded)) / BigInt(value));
  return { money: refunded - xu, xu };
}

/** "Bạn nhận lại 64.800đ và 35.200 xu.", or empty when nothing comes back. */
export function refundPartsText({ money, xu }: RefundParts): string {
  const parts = [
    money > 0 ? `${number.format(money)}đ` : "",
    xu > 0 ? `${number.format(xu)} xu` : "",
  ].filter(Boolean);
  return parts.length > 0 ? `Bạn nhận lại ${parts.join(" và ")}.` : "";
}
