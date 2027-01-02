"use client";

import { ActionError } from "@/components/ActionError";

import {
  subscribeAlertAction,
  unsubscribeAlertAction,
} from "@/features/notification/actions";
import { trackEcommerce } from "@fe-platform/analytics";
import { AlertType } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState, useTransition } from "react";

/**
 * "Notify me" toggles on the listing page: price-drop and back-in-stock.
 * Each is an independent subscribe/unsubscribe against notification
 * (gateway-only, via server actions). Rendered by the listing slot.
 */
export interface AlertState {
  priceDropSubId?: string;
  backInStockSubId?: string;
}

const TYPE_META: Record<
  "price_drop" | "back_in_stock",
  { type: AlertType; label: string; icon: string }
> = {
  price_drop: {
    type: AlertType.PRICE_DROP,
    label: labelOf("alertType", "PRICE_DROP"),
    icon: "📉",
  },
  back_in_stock: {
    type: AlertType.BACK_IN_STOCK,
    label: labelOf("alertType", "BACK_IN_STOCK"),
    icon: "📦",
  },
};

function ToggleButton({
  listingId,
  kind,
  initialSubId,
  loggedIn,
}: {
  listingId: string;
  kind: "price_drop" | "back_in_stock";
  initialSubId?: string;
  loggedIn: boolean;
}) {
  const meta = TYPE_META[kind];
  const [subId, setSubId] = useState<string | undefined>(initialSubId);
  const [pending, start] = useTransition();
  const toast = useToast();
  const [failure, setFailure] = useState("");
  const active = Boolean(subId);

  function toggle() {
    if (!loggedIn) {
      toast.info("Vui lòng đăng nhập để nhận thông báo.");
      return;
    }
    setFailure("");
    start(async () => {
      if (active && subId) {
        const res = await unsubscribeAlertAction(subId, listingId);
        if (res.ok) {
          setSubId(undefined);
          toast.info(`Đã tắt thông báo ${meta.label.toLowerCase()}.`);
        } else {
          setFailure(res.message || "Hủy thông báo thất bại.");
        }
      } else {
        const res = await subscribeAlertAction(listingId, meta.type);
        if (res.ok) {
          setSubId(res.subscriptionId || "pending");
          trackEcommerce("alert_subscribe", {
            items: [{ itemId: listingId }],
            properties: { alert_type: kind },
          });
          toast.success(`✓ Sẽ báo khi ${meta.label.toLowerCase()}!`);
        } else {
          setFailure(res.message || "Đăng ký thông báo thất bại.");
        }
      }
    });
  }

  return (
    <span className="inline-flex flex-col items-start gap-1">
      <button
        type="button"
        data-testid="alert-toggle"
        data-type={kind}
        data-active={active ? "true" : "false"}
        aria-pressed={active}
        onClick={toggle}
        disabled={pending}
        className={`inline-flex min-h-touch items-center gap-2 rounded-xl border px-4 text-sm font-medium transition disabled:opacity-60 ${
          active
            ? "border-action-primary bg-surface-brand text-action-primary"
            : "border-border-strong text-text-secondary hover:border-action-primary hover:text-action-primary"
        }`}
      >
        <span>{meta.icon}</span>
        <span>
          {active ? "Đang theo dõi" : "Báo tôi khi"} {meta.label.toLowerCase()}
        </span>
      </button>
      <ActionError message={failure} />
    </span>
  );
}

export function AlertToggle({
  listingId,
  initial,
  loggedIn,
}: {
  listingId: string;
  initial: AlertState;
  loggedIn: boolean;
}) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <span className="w-full text-sm text-text-secondary sm:w-auto">
        🔔 Nhận thông báo:
      </span>
      <ToggleButton
        listingId={listingId}
        kind="price_drop"
        initialSubId={initial.priceDropSubId}
        loggedIn={loggedIn}
      />
      <ToggleButton
        listingId={listingId}
        kind="back_in_stock"
        initialSubId={initial.backInStockSubId}
        loggedIn={loggedIn}
      />
    </div>
  );
}
