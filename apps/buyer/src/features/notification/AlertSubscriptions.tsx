"use client";

import { ActionError } from "@/components/ActionError";

import { AlertType } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";
import { removeAlertSubscriptionAction } from "./actions";

export interface AlertSubscriptionRow {
  id: string;
  listingId: string;
  type: AlertType;
  title: string;
}

function typeLabel(type: AlertType): string {
  return labelOf("alertType", AlertType[type]);
}

function dataType(type: AlertType): string {
  switch (type) {
    case AlertType.PRICE_DROP:
      return "price_drop";
    case AlertType.BACK_IN_STOCK:
      return "back_in_stock";
    default:
      return "unknown";
  }
}

/**
 * Manage the user's price-drop / back-in-stock alert subscriptions from the
 * notifications area. Gateway-only via server actions.
 */
export function AlertSubscriptions({
  initial,
}: {
  initial: AlertSubscriptionRow[];
}) {
  const [rows, setRows] = useState<AlertSubscriptionRow[]>(initial);
  const [removing, setRemoving] = useState<string | null>(null);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  function remove(id: string, listingId: string) {
    setRemoving(id);
    setFailure("");
    void run(async () => {
      const res = await removeAlertSubscriptionAction(id, listingId);
      if (res.ok) {
        setRows((prev) => prev.filter((r) => r.id !== id));
        toast.info("Đã hủy theo dõi thông báo.");
      } else {
        setFailure(res.error);
      }
    }).finally(() => setRemoving(null));
  }

  return (
    <Card>
      <CardHeader>
        <div>
          <h2 className="text-base font-semibold text-text-primary">
            Thông báo đang theo dõi
          </h2>
          <p className="mt-0.5 text-xs text-text-secondary">
            Sản phẩm bạn đã bật báo giảm giá hoặc có hàng lại.
          </p>
        </div>
      </CardHeader>
      <ActionError message={failure} />
      {rows.length === 0 ? (
        <Empty description='Bạn chưa theo dõi thông báo cho sản phẩm nào. Mở một sản phẩm và bật "Báo tôi khi giảm giá / có hàng lại".' />
      ) : (
        <CardContent>
          <div>
            <ul className="divide-y divide-border-subtle">
              {rows.map((r) => (
                <li
                  key={r.id}
                  data-testid="alert-subscription"
                  data-type={dataType(r.type)}
                  className="flex items-center justify-between gap-3 py-3"
                >
                  <div className="min-w-0 space-y-1">
                    <span className="block truncate text-sm font-medium text-text-primary">
                      <Link href={`/listing/${r.listingId}`} variant="subtle">
                        {r.title}
                      </Link>
                    </span>
                    <Tag>{typeLabel(r.type)}</Tag>
                  </div>
                  <Button
                    size="sm"
                    variant="outline"
                    isLoading={pending && removing === r.id}
                    disabled={pending}
                    onClick={() => remove(r.id, r.listingId)}
                  >
                    Hủy
                  </Button>
                </li>
              ))}
            </ul>
          </div>
        </CardContent>
      )}
    </Card>
  );
}
