import { DiscountType, type ViewVoucher } from "@/lib/gateway/promotion";
import {
  discountTypeText,
  voucherScopeText,
} from "@fe-platform/contract/views/vouchers";
import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Progress } from "@fe-platform/ui/adapters/Progress";
import { Tag } from "@fe-platform/ui/adapters/Tag";

import { SaveVoucherButton } from "./SaveVoucherButton";
import { isShopVoucher } from "./domain/offers";

function title(v: ViewVoucher): string {
  if (v.discountType === DiscountType.PERCENT) {
    const cap =
      v.maxDiscount > 0 ? ` tối đa ${formatMoney(v.maxDiscount)}` : "";
    return `Giảm ${v.discountValue}%${cap}`;
  }
  return `Giảm ${formatMoney(v.discountValue)}`;
}

/**
 * One voucher from promotion. Only real figures are shown: the discount,
 * minimum spend, expiry and a usage bar from the real used / quota (no bar for
 * an unlimited quota).
 */
export function VoucherCard({
  voucher: v,
  loginHref,
}: {
  voucher: ViewVoucher;
  loginHref?: string;
}) {
  const limited = v.quota > 0;
  return (
    <div className="grid h-full">
      <Card data-testid="voucher-card" data-code={v.code} hoverable>
        <div className="flex h-full flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center gap-2">
            <Tag color="primary">{v.code}</Tag>
            <Tag color="neutral">{discountTypeText(v.discountType)}</Tag>
            <Tag color="neutral">{voucherScopeText(v.scope)}</Tag>
          </div>

          <div className="min-w-0">
            <h3 className="text-base font-semibold text-text-primary">
              {title(v)}
            </h3>
            <p className="mt-0.5 text-sm text-text-secondary">
              {v.minSpend > 0
                ? `Cho đơn từ ${formatMoney(v.minSpend)}`
                : "Không yêu cầu đơn tối thiểu"}
            </p>
            {v.endsAt && (
              <p className="mt-0.5 text-xs text-text-secondary">
                HSD: {v.endsAt}
              </p>
            )}
            {v.saved && (
              <p className="mt-0.5 text-xs text-text-secondary">
                Lưu mã không giữ lượt dùng; mã có thể hết trước khi bạn dùng.
              </p>
            )}
          </div>

          <div className="mt-auto flex items-center justify-between gap-4 border-t border-border-subtle pt-3">
            <div className="min-w-0 flex-1">
              {limited && (
                <>
                  <p className="mb-1 text-xs text-text-secondary">
                    Đã dùng {v.used}/{v.quota}
                  </p>
                  <Progress
                    size="sm"
                    showInfo={false}
                    label={`Đã dùng ${v.code}`}
                    percent={(v.used / v.quota) * 100}
                  />
                </>
              )}
            </div>
            <span className="flex shrink-0 items-start gap-2">
              {(v.savable || v.saved) &&
                (loginHref ? (
                  <Link href={loginHref} variant="outline" size="sm">
                    Lưu
                  </Link>
                ) : (
                  <SaveVoucherButton voucherId={v.id} saved={v.saved} />
                ))}
              {isShopVoucher(v) && (
                <Link href={`/shop/${v.sellerId}`} variant="primary" size="sm">
                  Xem shop
                </Link>
              )}
            </span>
          </div>
        </div>
      </Card>
    </div>
  );
}
