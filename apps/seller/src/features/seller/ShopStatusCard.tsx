"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useState } from "react";

import type { ShopSaleStatus } from "@fe-platform/contract/views/shops";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Tag } from "@fe-platform/ui/adapters/Tag";

import { closeShopAction, reopenShopAction } from "./actions";
import { ConfirmDialog } from "./marketing/ConfirmDialog";

export function ShopStatusCard({
  shopId,
  status,
  suspendReason,
}: {
  shopId: string;
  status: ShopSaleStatus;
  suspendReason: string;
}) {
  const [shown, setShown] = useState({ status, suspendReason });
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function change(action: typeof closeShopAction) {
    setError("");
    const ran = await run(() => action(shopId));
    setConfirming(false);
    if (!ran.ok) return;
    const res = ran.value;
    if (!res.ok) setError(res.error);
    else if (res.data) setShown(res.data);
  }

  return (
    <Card>
      <CardContent>
        <div className="max-w-xl space-y-3">
          {shown.status === "suspended" ? (
            <Alert
              type="error"
              title="Cửa hàng đang bị tạm dừng"
              description={`${shown.suspendReason ? `Lý do: ${shown.suspendReason}. ` : ""}Mở lại cửa hàng không gỡ được lệnh tạm dừng.`}
            />
          ) : (
            <>
              <div className="flex items-center gap-2 text-sm">
                <span>Trạng thái cửa hàng:</span>
                <Tag color={shown.status === "active" ? "success" : "warning"}>
                  {labelOf("shopStatus", shown.status)}
                </Tag>
              </div>
              {shown.status === "active" && (
                <Button
                  variant="outline"
                  onClick={() => setConfirming(true)}
                  disabled={pending}
                >
                  Tạm đóng cửa hàng
                </Button>
              )}
              {shown.status === "closed" && (
                <Button
                  onClick={() => change(reopenShopAction)}
                  isLoading={pending}
                >
                  Mở lại cửa hàng
                </Button>
              )}
            </>
          )}
          {error && <Alert type="error" description={error} />}
        </div>
        <ConfirmDialog
          open={confirming}
          title="Tạm đóng cửa hàng?"
          description="Sản phẩm sẽ rời khỏi trang bán, các đơn đang mở vẫn phải xử lý và bạn vẫn mua hàng được."
          pending={pending}
          onConfirm={() => change(closeShopAction)}
          onCancel={() => setConfirming(false)}
        />
      </CardContent>
    </Card>
  );
}
