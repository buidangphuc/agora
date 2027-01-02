"use client";

import { BottomBar } from "@fe-platform/ui/adapters/BottomBar";
import { Button } from "@fe-platform/ui/adapters/Button";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { usePurchase } from "./PurchaseContext";

export function BuyBar() {
  const { selected, displayPrice, pending, add } = usePurchase();
  const outOfStock = selected.stock <= 0;
  const busy = pending !== null;

  return (
    <BottomBar
      testId="buy-bar"
      spacer={false}
      action={
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <PriceTag price={displayPrice} size="lg" />
          <div className="grid grid-cols-2 gap-2 sm:flex">
            <Button
              variant="secondary"
              size="md"
              data-testid="bar-add-to-cart"
              disabled={outOfStock || busy}
              isLoading={pending === "add"}
              onClick={() => add(false)}
            >
              Thêm vào giỏ
            </Button>
            <Button
              variant="primary"
              size="md"
              data-testid="bar-buy-now"
              disabled={outOfStock || busy}
              isLoading={pending === "buy"}
              onClick={() => add(true)}
            >
              Mua ngay
            </Button>
          </div>
        </div>
      }
    />
  );
}
