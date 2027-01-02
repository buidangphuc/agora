"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useState } from "react";

import type { ShopSaleStatus } from "@fe-platform/contract/views/shops";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Tag } from "@fe-platform/ui/adapters/Tag";

import { closeShopAction, reopenShopAction } from "./actions";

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
    const res = await action(shopId);
    if (res.ok && res.data) setShown(res.data);
    return res;
  }

  async function reopen() {
    const ran = await run(() => change(reopenShopAction));
    if (ran.ok && !ran.value.ok) setError(ran.value.error);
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
                <Button onClick={reopen} isLoading={pending}>
                  Mở lại cửa hàng
                </Button>
              )}
            </>
          )}
          {error && <Alert type="error" description={error} />}
        </div>
        <ConfirmDialog
          isOpen={confirming}
          onClose={() => setConfirming(false)}
          title="Tạm đóng cửa hàng?"
          consequence="Sản phẩm sẽ rời khỏi trang bán, các đơn đang mở vẫn phải xử lý và bạn vẫn mua hàng được."
          confirmText="Xác nhận đóng"
          tone="danger"
          onConfirm={() => change(closeShopAction)}
        />
      </CardContent>
    </Card>
  );
}
