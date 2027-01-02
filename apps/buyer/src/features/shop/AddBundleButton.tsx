"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";
import { unstable_rethrow, useRouter } from "next/navigation";
import { useState } from "react";

import { addBundleToCartAction } from "@/features/cart/actions";
import { loginPath } from "@fe-platform/session/return-url";

export function AddBundleButton({
  bundleId,
  shopId,
}: {
  bundleId: string;
  shopId: string;
}) {
  const router = useRouter();
  const action = useAsyncAction();
  const [added, setAdded] = useState(false);
  const [unavailable, setUnavailable] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onClick() {
    await action.run(async () => {
      setError(null);
      try {
        const res = await addBundleToCartAction(bundleId);
        if (res.ok) {
          setAdded(true);
        } else if ("unauthenticated" in res && res.unauthenticated) {
          router.push(loginPath(`/shop/${shopId}`));
        } else if ("unavailable" in res && res.unavailable) {
          setUnavailable(true);
        } else {
          setError(res.error);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        setError("Thêm combo vào giỏ hàng thất bại.");
      }
    });
  }

  if (unavailable) {
    return <p className="mt-2 text-text-secondary">Combo tạm không khả dụng</p>;
  }

  return (
    <div className="mt-2">
      {added ? (
        <p>
          Đã thêm combo.{" "}
          <Link href="/cart" className="underline">
            Xem giỏ hàng
          </Link>
        </p>
      ) : null}
      <button
        type="button"
        onClick={onClick}
        disabled={action.isRunning}
        className="mt-1 min-h-touch rounded-xs bg-action-primary px-3 py-1 text-text-inverse disabled:opacity-50"
      >
        Thêm combo vào giỏ
      </button>
      {error ? (
        <p role="alert" className="mt-1 text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}
