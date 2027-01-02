"use client";

import { ActionError } from "@/components/ActionError";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { useState, useTransition } from "react";

import { trackEcommerce } from "@fe-platform/analytics";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { followSellerAction, unfollowSellerAction } from "./actions";

/**
 * Follow / Unfollow a shop. Optimistic toggle wired to engagement through
 * the gateway via server actions. Thin — styling to be revamped later.
 */
export function FollowSellerButton({
  sellerId,
  initialFollowing,
}: {
  sellerId: string;
  initialFollowing: boolean;
}) {
  const [following, setFollowing] = useState(initialFollowing);
  const [pending, start] = useTransition();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  function toggle() {
    setFailure("");
    const next = !following;
    setFollowing(next);
    start(async () => {
      const res = next
        ? await followSellerAction(sellerId)
        : await unfollowSellerAction(sellerId);
      if (res.ok) {
        if (next)
          trackEcommerce("follow_seller", {
            properties: { seller_id: sellerId },
          });
        toast.success(next ? "✓ Đã theo dõi shop." : "Đã bỏ theo dõi shop.");
      } else {
        setFollowing(!next);
        setFailure(res.message || GENERIC_ERROR_MESSAGE);
      }
    });
  }

  return (
    <span className="relative inline-block">
      <button
        type="button"
        onClick={toggle}
        disabled={pending}
        className={`min-h-touch rounded-lg px-3 py-1.5 text-sm font-semibold transition disabled:opacity-60 ${
          following
            ? "bg-text-inverse/20 text-text-inverse"
            : "bg-surface-card text-action-primary hover:bg-surface-warning"
        }`}
      >
        {following ? "✓ Đang theo dõi" : "+ Theo dõi"}
      </button>
      <ActionError message={failure} floating />
    </span>
  );
}
