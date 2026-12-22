"use client";

import { usePathname, useSearchParams } from "next/navigation";

import { Stepper } from "@fe-platform/ui/adapters/Stepper";
import { useCheckoutPending } from "./CheckoutPending";
import {
  CHECKOUT_STEPS,
  type CheckoutStep,
  checkoutHref,
  stepIndex,
} from "./domain/checkoutParams";

export const STEP_TITLES: Record<CheckoutStep, string> = {
  address: "Địa chỉ",
  shipping: "Vận chuyển",
  payment: "Thanh toán",
  confirm: "Xác nhận",
};

/**
 * The four-step Stepper. The current step is read from `?step=` (the page has
 * already validated it); completed steps link back with the selections kept.
 * Navigation is inert while an order is being placed. When the checkout
 * kill-switch is off the wizard is not rendered on /checkout (an info Result is
 * shown instead), so the Stepper is hidden there too.
 */
export function CheckoutStepper({
  checkoutEnabled = true,
}: {
  checkoutEnabled?: boolean;
}) {
  const params = useSearchParams();
  const pathname = usePathname();
  const { pending } = useCheckoutPending();
  const raw = params.get("step");
  const current: CheckoutStep = CHECKOUT_STEPS.includes(raw as CheckoutStep)
    ? (raw as CheckoutStep)
    : "address";
  const currentIndex = stepIndex(current);
  const payRaw = params.get("pay");
  const itemsRaw = params.get("items");
  const sv: Record<string, string> = {};
  for (const entry of params.getAll("sv")) {
    const i = entry.indexOf(":");
    if (i <= 0 || i === entry.length - 1) continue;
    const seller = entry.slice(0, i);
    if (!(seller in sv)) sv[seller] = entry.slice(i + 1);
  }

  if (!checkoutEnabled && pathname === "/checkout") return null;

  return (
    <div className="w-full">
      <Stepper
        steps={CHECKOUT_STEPS.map((step, i) => ({
          id: step,
          title: STEP_TITLES[step],
          status:
            i < currentIndex
              ? "complete"
              : i === currentIndex
                ? "current"
                : "upcoming",
          ...(i < currentIndex
            ? {
                href: checkoutHref({
                  step,
                  addr: params.get("addr") ?? undefined,
                  pay: payRaw === null ? undefined : Number(payRaw),
                  items: itemsRaw ? itemsRaw.split(",").filter(Boolean) : [],
                  sv,
                  pv: params.get("pv") || undefined,
                }),
                disabled: pending,
              }
            : {}),
        }))}
      />
      <p className="mt-2 text-xs text-text-secondary sm:hidden">
        Bước {currentIndex + 1}/{CHECKOUT_STEPS.length}: {STEP_TITLES[current]}
      </p>
    </div>
  );
}
