"use client";

import { type ReactNode, useState } from "react";

import { BottomBar } from "@fe-platform/ui/adapters/BottomBar";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Drawer } from "@fe-platform/ui/adapters/Drawer";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";

/**
 * Mobile-only sticky bottom bar: the total, a "Chi tiết" button opening a Drawer
 * with the full breakdown (`children`, rendered on the server) and the primary
 * action. Hidden from lg up, where the summary card is shown instead.
 */
export function MobileSummaryBar({
  total,
  label = "Tổng cộng",
  action,
  notice,
  children,
}: {
  total: number;
  label?: string;
  action: ReactNode;
  notice?: ReactNode;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <BottomBar
        testId="mobile-summary-bar"
        spacer={false}
        reason={
          notice ? (
            <div data-testid="mobile-summary-notice" className="space-y-1">
              {notice}
            </div>
          ) : undefined
        }
        action={
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-xs text-text-secondary">{label}</p>
                <PriceTag price={total} size="lg" />
              </div>
              <Button variant="outline" size="md" onClick={() => setOpen(true)}>
                Chi tiết
              </Button>
            </div>
            <div className="flex flex-col">{action}</div>
          </div>
        }
      />
      <Drawer
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Chi tiết đơn hàng"
        placement="right"
      >
        {children}
      </Drawer>
    </>
  );
}
