import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney, formatParts } from "@fe-platform/contract/views/money";

export interface RefundQuoteView {
  money: number;
  xu: number;
  channel: UndoChannel;
  asked?: number;
  goods?: number;
  shipping?: number;
  platformVoucher?: number;
}

function payerLines({
  money,
  xu,
  channel,
  platformVoucher = 0,
  reader,
}: RefundQuoteView & { reader?: "seller" }): string[] {
  if (channel !== UndoChannel.SELLER_CASH) {
    return money + xu > 0
      ? [
          `Agora hoàn cho người mua. Ví của ${reader ? "bạn" : "người bán"} bị trừ khi khoản hoàn được ghi sổ.`,
        ]
      : [];
  }
  const debited = xu + platformVoucher;
  return [
    money > 0
      ? `${reader ? `Bạn sẽ trả ${formatMoney(money)}` : "Người bán trả"} tiền mặt cho người mua. Agora không chuyển khoản tiền này.`
      : "",
    debited > 0
      ? `Ví của ${reader ? "bạn" : "người bán"} bị trừ thêm ${formatMoney(debited)}.`
      : "",
  ].filter(Boolean);
}

export function RefundQuote({
  quote,
  reader,
}: {
  quote: RefundQuoteView;
  reader?: "seller";
}) {
  const {
    money,
    xu,
    asked = 0,
    goods = 0,
    shipping = 0,
    platformVoucher = 0,
  } = quote;
  const comesBack = money + xu > 0;
  const lines = [
    ["Tiền hàng", comesBack && goods > 0 ? formatMoney(goods) : ""],
    ["Phí vận chuyển", comesBack && shipping > 0 ? formatMoney(shipping) : ""],
    [
      "Voucher sàn thu lại",
      platformVoucher > 0 ? formatMoney(platformVoucher) : "",
    ],
    ["Người mua nhận lại", comesBack ? formatParts(money, xu) : ""],
  ].filter(([, value]) => value !== "");

  return (
    <div className="space-y-2 text-sm text-text-secondary">
      {!comesBack && (
        <p>{labelOf("undoFact", asked > 0 ? "NOTHING_MORE" : "NOTHING_DUE")}</p>
      )}
      {lines.length > 0 && (
        <dl className="space-y-1">
          {lines.map(([label, value]) => (
            <div key={label} className="flex justify-between gap-4">
              <dt>{label}</dt>
              <dd className="text-right font-semibold text-text-primary">
                {value}
              </dd>
            </div>
          ))}
        </dl>
      )}
      {payerLines({ ...quote, reader }).map((line) => (
        <p key={line}>{line}</p>
      ))}
    </div>
  );
}
