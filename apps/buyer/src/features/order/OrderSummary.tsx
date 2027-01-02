import type { ReactNode } from "react";

import { formatPrice } from "@/components/ui/format";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { MobileSummaryBar } from "./MobileSummaryBar";
import type { ShippingFee } from "./domain/shippingCopy";

export interface OrderSummaryProps {
  itemCount: number;
  subtotal: number;
  /** Server-previewed voucher discount (0 when none). */
  discount: number;
  /** Server total, shown unchanged. */
  total?: number;
  voucherCode?: string;
  /** null while no address is chosen yet (cart): the fee is shown as pending. */
  shipping: ShippingFee | null;
  /** Primary action of the card (desktop). */
  action: ReactNode;
  /** Compact action for the mobile bottom bar (defaults to `action`). */
  mobileAction?: ReactNode;
  /** Optional notice above the action (kill-switch, saga failure slot). */
  notice?: ReactNode;
  /** Omit the discount row (cart partial selection). */
  hideDiscount?: boolean;
  /** Server bundle discount total; the "Giảm giá combo" row shows when > 0. */
  bundleDiscount?: number;
  /** Xu that the quote uses; the row shows when > 0. */
  xu?: number;
}

function SummaryRows({
  itemCount,
  subtotal,
  discount,
  total: serverTotal,
  voucherCode,
  shipping,
  hideDiscount,
  bundleDiscount = 0,
  xu = 0,
}: Omit<OrderSummaryProps, "action" | "mobileAction" | "notice">) {
  const total = serverTotal ?? subtotal - discount;
  return (
    <Descriptions
      bordered={false}
      column={1}
      items={[
        {
          key: "subtotal",
          label: `Tạm tính (${itemCount} sản phẩm)`,
          children: formatPrice(subtotal),
        },
        ...(bundleDiscount > 0
          ? [
              {
                key: "bundle-discount",
                label: "Giảm giá combo",
                children: (
                  <span data-testid="bundle-discount">
                    -{formatPrice(bundleDiscount)}
                  </span>
                ),
              },
            ]
          : []),
        ...(hideDiscount
          ? []
          : [
              {
                key: "discount",
                // Label is constant: a Tag in the 1/3-width <dt> wraps to a second
                // line (+16px). The code chip sits in the value, in a fixed-height
                // line box, so applying/removing a voucher never shifts layout.
                label: "Giảm giá",
                children: (
                  <span className="inline-flex h-4 items-center gap-1.5 whitespace-nowrap">
                    {voucherCode ? (
                      <Tag color="success">{voucherCode}</Tag>
                    ) : null}
                    <span data-testid="voucher-discount">
                      {discount > 0 ? `-${formatPrice(discount)}` : "-"}
                    </span>
                  </span>
                ),
              },
            ]),
        {
          key: "shipping",
          label: "Phí vận chuyển",
          children:
            shipping === null ? (
              <span className="font-normal text-text-secondary">
                Tính ở bước thanh toán
              </span>
            ) : shipping.isFree ? (
              <Tag color="success">Freeship</Tag>
            ) : (
              formatPrice(shipping.fee)
            ),
        },
        ...(xu > 0
          ? [{ key: "xu", label: "Xu", children: `-${formatPrice(xu)}` }]
          : []),
        {
          key: "total",
          label: xu > 0 ? "Còn phải trả" : "Tổng cộng",
          children: (
            <span data-testid="order-total">
              <PriceTag price={total} size="lg" />
            </span>
          ),
        },
      ]}
    />
  );
}

/**
 * Same rows in the same positions in every step (discount always renders), so
 * a changed selection only changes text. Desktop: sticky card. Mobile: bottom
 * bar + Drawer.
 */
export function OrderSummary({
  action,
  mobileAction,
  notice,
  ...rows
}: OrderSummaryProps) {
  const total = rows.total ?? rows.subtotal - rows.discount;
  return (
    <>
      <div className="hidden lg:sticky lg:top-4 lg:block">
        <Card data-testid="order-summary">
          <CardHeader>
            <CardTitle>Tóm tắt đơn hàng</CardTitle>
          </CardHeader>
          <CardContent>
            <div className="space-y-4">
              <SummaryRows {...rows} />
              {notice}
              {action}
            </div>
          </CardContent>
        </Card>
      </div>
      <MobileSummaryBar
        total={total}
        label={rows.xu ? "Còn phải trả" : undefined}
        action={mobileAction ?? action}
        notice={notice}
      >
        <SummaryRows {...rows} />
      </MobileSummaryBar>
    </>
  );
}
