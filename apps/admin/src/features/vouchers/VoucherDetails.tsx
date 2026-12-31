import { formatPrice } from "@/components/ui/format";
import type { VoucherView } from "@/lib/gateway/vouchers";
import { labelOf } from "@fe-platform/contract/views/labels";
import {
  type VoucherState,
  voucherState,
  voucherStateText,
} from "@fe-platform/contract/views/vouchers";
import { Badge, type BadgeVariant } from "@fe-platform/ui/adapters/Badge";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";

import { describeUsage, formatVnDateTime } from "./domain/voucherFormat";

const STATE_VARIANT: Record<VoucherState, BadgeVariant> = {
  upcoming: "neutral",
  active: "success",
  ended: "neutral",
  exhausted: "warning",
  stopped: "neutral",
};

export function describeDiscount(
  v: Pick<VoucherView, "discountType" | "discountValue" | "maxDiscount">,
): string {
  if (v.discountType === "percent") {
    const cap =
      v.maxDiscount > 0
        ? `, tối đa ${formatPrice(v.maxDiscount)}`
        : ", không giới hạn mức giảm";
    return `Giảm ${v.discountValue}%${cap}`;
  }
  if (v.discountType === "fixed") {
    return `Giảm ${formatPrice(v.discountValue)}`;
  }
  return labelOf("discountType", v.discountType);
}

export function describeMinSpend(minSpend: number): string {
  return minSpend > 0 ? formatPrice(minSpend) : "Không yêu cầu";
}

export function VoucherStateBadge({
  voucher,
  now,
}: {
  voucher: VoucherView;
  now: Date;
}) {
  const state = voucherState(voucher, now);
  return (
    <Badge variant={STATE_VARIANT[state]} data-testid="voucher-state">
      {voucherStateText(state)}
    </Badge>
  );
}

export function VoucherDetails({
  voucher,
  now,
  title,
}: {
  voucher: VoucherView;
  now: Date;
  title?: string;
}) {
  return (
    <div data-testid="voucher-details">
      <Descriptions
        title={title}
        column={2}
        items={[
          { key: "code", label: "Mã voucher", children: voucher.code },
          {
            key: "state",
            label: "Trạng thái",
            children: <VoucherStateBadge voucher={voucher} now={now} />,
          },
          {
            key: "scope",
            label: "Phạm vi",
            children: labelOf("voucherScope", voucher.scope),
          },
          {
            key: "discount",
            label: "Mức giảm",
            children: describeDiscount(voucher),
          },
          {
            key: "minSpend",
            label: "Đơn tối thiểu",
            children: describeMinSpend(voucher.minSpend),
          },
          {
            key: "usage",
            label: "Đã dùng / lượt tối đa",
            children: describeUsage(voucher),
          },
          {
            key: "startsAt",
            label: "Bắt đầu (giờ Việt Nam)",
            children: formatVnDateTime(voucher.startsAt),
          },
          {
            key: "endsAt",
            label: "Kết thúc (giờ Việt Nam)",
            children: formatVnDateTime(voucher.endsAt),
          },
          { key: "id", label: "ID", children: voucher.id },
        ]}
      />
    </div>
  );
}
