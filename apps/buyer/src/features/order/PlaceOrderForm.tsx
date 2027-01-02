"use client";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import type {
  ConfirmedAddressInput,
  ViewVoucherQuote,
} from "@/lib/gateway/orders";
import {
  type EcommerceItem,
  type ShippingTier,
  trackEcommerce,
} from "@fe-platform/analytics";
import { CheckoutVoucherScope } from "@fe-platform/contract/platform/order/v1/order_pb";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { unstable_rethrow, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useCheckoutPending } from "./CheckoutPending";
import { checkoutAction } from "./actions";
import { PAYMENT_TYPES } from "./domain/paymentOptions";

export const PLACE_ORDER_FORM_ID = "place-order-form";

/**
 * "Đặt hàng" in the mobile bottom bar: a second submit button of the same form,
 * so it goes through the same guard; disabled while an order is in flight.
 */
export function MobilePlaceOrderButton() {
  const { pending, placed } = useCheckoutPending();
  return (
    <Button
      type="submit"
      form={PLACE_ORDER_FORM_ID}
      size="lg"
      isLoading={pending && !placed}
      disabled={placed}
    >
      Đặt hàng
    </Button>
  );
}

export interface PlaceOrderFormProps {
  addressId: string;
  method: PaymentMethod;
  /** Server quotes; only the valid ones are placed. */
  vouchers: ViewVoucherQuote[];
  itemIds: string[];
  confirmedAddress: ConfirmedAddressInput;
  /** The total of the preview: booked as shown, and the `purchase` event. */
  total: number;
  /** Xu of the preview. */
  xuAmount: number;
  shippingTier: ShippingTier;
  items: EcommerceItem[];
  backHref: string;
}

/**
 * The Xác nhận actions. Double-submit protection (mandatory):
 *  - `inFlight` is a ref set synchronously BEFORE the first await, so a second
 *    activation in the same tick (double click, Enter) is a no-op even though
 *    React has not re-rendered the button as disabled yet;
 *  - while pending the button is `isLoading` (disabled, aria-busy, width kept)
 *    and Back / Stepper are inert;
 *  - after `ok:true` the lock is NOT released (no `finally`): the button stays
 *    disabled until the navigation to the payment / orders page completes;
 *  - after `ok:false` or a throw the lock is released and the saga Alert shows.
 */
export function PlaceOrderForm({
  addressId,
  method,
  vouchers,
  itemIds,
  confirmedAddress,
  total,
  xuAmount,
  shippingTier,
  items,
  backHref,
}: PlaceOrderFormProps) {
  const router = useRouter();
  const { pending, setPending, setPlaced } = useCheckoutPending();
  const inFlight = useRef(false);
  const buttonRef = useRef<HTMLButtonElement>(null);
  // One Idempotency-Key per checkout attempt: reused on a retry of the same
  // inputs (so a replay cannot place a second order), renewed after a success
  // or when address / payment method / voucher / items change.
  const attempt = useRef<{ key: string; sig: string } | null>(null);
  const [phase, setPhase] = useState<"idle" | "pending" | "done">("idle");
  const [error, setError] = useState<string | null>(null);
  const [addressMissing, setAddressMissing] = useState(false);
  const [goneItemId, setGoneItemId] = useState("");

  const valid = vouchers.filter((v) => v.valid);
  const shopVouchers = valid
    .filter((v) => v.scope === CheckoutVoucherScope.SHOP)
    .map((v) => ({ sellerId: v.sellerId, code: v.code }));
  const platformVoucherCode =
    valid.find((v) => v.scope === CheckoutVoucherScope.PLATFORM)?.code ?? "";

  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      setPending(false);
    };
  }, [setPending]);

  function release() {
    inFlight.current = false;
    setPhase("idle");
    setPending(false);
  }

  function attemptKey(): string {
    const sig = JSON.stringify([
      addressId,
      method,
      shopVouchers,
      platformVoucherCode,
      confirmedAddress,
      itemIds,
      items.map((i) => [i.itemId, i.quantity, i.price]),
      xuAmount,
      total,
    ]);
    if (!attempt.current || attempt.current.sig !== sig) {
      attempt.current = { key: crypto.randomUUID(), sig };
    }
    return attempt.current.key;
  }

  async function placeOrder() {
    if (inFlight.current) return;
    inFlight.current = true;
    setPhase("pending");
    setPending(true);
    setError(null);
    setAddressMissing(false);
    try {
      const res = await checkoutAction({
        addressId,
        itemIds,
        paymentMethod: method,
        shopVouchers,
        platformVoucherCode,
        confirmedAddress,
        xuAmount,
        expectedTotal: total,
        idempotencyKey: attemptKey(),
      });
      if (!res.ok) {
        release();
        if (res.priceChanged || res.addressChanged || res.quoteChanged)
          router.refresh();
        setAddressMissing(res.addressNotFound === true);
        setGoneItemId(res.goneItemId ?? "");
        setError(res.error || "Đặt hàng thất bại.");
        return;
      }
      trackEcommerce("purchase", {
        transactionId: res.data?.orderIds[0] || `order-${Date.now()}`,
        currency: "VND",
        value: total,
        coupon: platformVoucherCode || undefined,
        shippingTier,
        paymentType: PAYMENT_TYPES[method],
        items,
      });
      attempt.current = null; // the next checkout is a new attempt
      setPhase("done");
      if (mounted.current) setPlaced();
      router.push(res.data?.nextUrl || "/account/orders?success=1");
    } catch (thrown) {
      unstable_rethrow(thrown);

      const message = GENERIC_ERROR_MESSAGE;
      release();
      setError(message);
    }
  }

  function focusSubmit() {
    const inPage = buttonRef.current;
    const inBar = document.querySelector<HTMLButtonElement>(
      `button[form="${PLACE_ORDER_FORM_ID}"]`,
    );
    (inPage?.offsetParent ? inPage : (inBar ?? inPage))?.focus();
  }

  const locked = pending || phase !== "idle";

  return (
    <form
      id={PLACE_ORDER_FORM_ID}
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        void placeOrder();
      }}
    >
      {/* Fixed slot above the actions: the Alert never moves the CTA. */}
      <div data-testid="saga-alert-slot" className="min-h-28">
        {error && (
          <Alert
            type="error"
            title="Không thể đặt hàng"
            description={error}
            action={
              <span className="flex flex-wrap gap-2">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    setError(null);
                    focusSubmit();
                  }}
                >
                  Thử lại
                </Button>
                {addressMissing && (
                  <Link
                    href="/checkout?step=address"
                    variant="outline"
                    size="xs"
                  >
                    Chọn địa chỉ giao hàng
                  </Link>
                )}
                <Link
                  href={
                    goneItemId
                      ? `/cart?gone=${encodeURIComponent(goneItemId)}`
                      : "/cart"
                  }
                  variant="outline"
                  size="xs"
                >
                  Quay lại giỏ hàng
                </Link>
              </span>
            }
          />
        )}
      </div>

      <div className="flex items-center justify-between gap-3">
        {locked ? (
          <span
            aria-disabled="true"
            className="cursor-not-allowed text-sm font-medium text-text-disabled"
          >
            Quay lại
          </span>
        ) : (
          <span className="text-sm font-medium text-text-secondary">
            <Link href={backHref} variant="subtle">
              Quay lại
            </Link>
          </span>
        )}
        <span className="hidden lg:block">
          <Button
            ref={buttonRef}
            type="submit"
            size="lg"
            isLoading={phase === "pending"}
            disabled={phase === "done"}
          >
            Đặt hàng
          </Button>
        </span>
      </div>
    </form>
  );
}
