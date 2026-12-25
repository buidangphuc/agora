"use client";

import { formatPrice } from "@/components/ui/format";
import type { ViewVoucher } from "@/lib/gateway/promotion";
import { trackEcommerce } from "@fe-platform/analytics";
import { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { voucherRefusalText } from "@fe-platform/contract/views/voucher-refusals";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { previewVoucherAction } from "./actions";

function describeVoucher(v: ViewVoucher): string {
  const off =
    v.discountType === DiscountType.PERCENT
      ? `Giảm ${v.discountValue}%`
      : `Giảm ${formatPrice(v.discountValue)}`;
  const cap =
    v.discountType === DiscountType.PERCENT && v.maxDiscount > 0
      ? `, tối đa ${formatPrice(v.maxDiscount)}`
      : "";
  const min = v.minSpend > 0 ? ` · Đơn từ ${formatPrice(v.minSpend)}` : "";
  return `${off}${cap}${min}`;
}

/**
 * Voucher selector row + modal. The applied code lives in `?voucher=`; the
 * discount is previewed by the server (previewVoucherAction), never computed
 * here. An invalid code leaves any applied voucher unchanged.
 */
export function VoucherModal({
  vouchers,
  myVouchers = [],
  subtotal,
  sellerId,
  appliedCode,
  appliedDiscount,
}: {
  vouchers: ViewVoucher[];
  myVouchers?: ViewVoucher[];
  subtotal: number;
  sellerId: string;
  appliedCode?: string;
  appliedDiscount: number;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const apply = useAsyncAction();
  const applying = apply.isRunning;
  const mine = new Set(myVouchers.map((v) => v.code));
  const offers = [
    { legend: "Voucher của bạn", vouchers: myVouchers },
    {
      legend: "Voucher khả dụng",
      vouchers: vouchers.filter((v) => !mine.has(v.code)),
    },
  ].filter((group) => group.vouchers.length > 0);

  function setVoucherParam(next: string | null) {
    const params = new URLSearchParams(searchParams.toString());
    if (next) params.set("voucher", next);
    else params.delete("voucher");
    const query = params.toString();
    router.replace(query ? `${pathname}?${query}` : pathname);
  }

  async function handleApply() {
    const trimmed = code.trim();
    if (!trimmed) return;
    setError("");
    await apply.run(async () => {
      try {
        const res = await previewVoucherAction(trimmed, subtotal, sellerId);
        trackEcommerce("apply_promotion", {
          coupon: trimmed,
          value: res.discountAmount || 0,
          properties: { valid: String(res.valid) },
        });
        if (!res.valid) {
          const msg = voucherRefusalText(res.refusal);
          setError(msg);
          toast.error(msg);
          return;
        }
        toast.success(
          `Đã áp dụng mã ${trimmed}: -${formatPrice(res.discountAmount)}`,
        );
        setOpen(false);
        setCode("");
        setVoucherParam(trimmed);
      } catch {
        const msg = "Không kiểm tra được mã giảm giá. Vui lòng thử lại.";
        setError(msg);
        toast.error(msg);
      }
    });
  }

  function handleRemove() {
    setVoucherParam(null);
    toast.info("Đã hủy áp dụng mã giảm giá.");
  }

  return (
    <>
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-3 p-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold text-text-primary">
              Mã giảm giá
            </span>
            {appliedCode && (
              <>
                <Tag
                  color="success"
                  closable
                  closeLabel={`Bỏ mã ${appliedCode}`}
                  onClose={handleRemove}
                >
                  {appliedCode}
                </Tag>
                {appliedDiscount > 0 && (
                  <span className="text-xs text-text-secondary">
                    -{formatPrice(appliedDiscount)}
                  </span>
                )}
              </>
            )}
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              setError("");
              setOpen(true);
            }}
          >
            {appliedCode ? "Đổi mã" : "Chọn hoặc nhập mã"}
          </Button>
        </div>
      </Card>

      <Modal
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Chọn mã giảm giá"
      >
        <div className="space-y-5">
          <form
            className="flex items-start gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void handleApply();
            }}
          >
            <div className="flex-1">
              <Input
                label="Nhập mã giảm giá"
                error={error || undefined}
                name="voucher_code"
                value={code}
                placeholder="Ví dụ: SAVE10"
                autoComplete="off"
                onChange={(e) => {
                  setCode(e.target.value);
                  if (error) setError("");
                }}
              />
            </div>
            <span className="mt-6">
              <Button
                type="submit"
                isLoading={applying}
                disabled={!code.trim()}
              >
                Áp dụng
              </Button>
            </span>
          </form>

          {offers.length === 0 && (
            <Empty description="Chưa có voucher khả dụng" />
          )}
          {offers.map((group) => (
            <RadioGroup
              key={group.legend}
              legend={group.legend}
              name="available_voucher"
              value={code}
              onChange={setCode}
              options={group.vouchers.map((v) => ({
                value: v.code,
                label: v.code,
                description: describeVoucher(v),
              }))}
            />
          ))}
        </div>
      </Modal>
    </>
  );
}
