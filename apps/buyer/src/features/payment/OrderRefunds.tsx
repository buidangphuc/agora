import { formatPrice } from "@/components/ui/format";
import {
  type ViewPaymentRefund,
  refundTransferText,
} from "@fe-platform/contract/views/payment";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";

export function OrderRefunds({ refunds }: { refunds: ViewPaymentRefund[] }) {
  const shown = refunds.flatMap((r) => {
    const text = refundTransferText(r.providerStatus);
    return text && r.amount > 0
      ? [{ key: r.id, label: text, children: formatPrice(r.amount) }]
      : [];
  });
  return shown.length > 0 ? (
    <Descriptions title="Hoàn tiền" items={shown} column={1} />
  ) : null;
}
