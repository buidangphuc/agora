"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { loginPath } from "@fe-platform/session/return-url";

import { getOrCreateThreadAction } from "./actions";

export function ChatWithSellerButton({
  sellerId,
  listingId,
  loggedIn,
}: {
  sellerId: string;
  listingId: string;
  loggedIn: boolean;
}) {
  const router = useRouter();
  const connect = useAsyncAction();
  const loading = connect.isRunning;
  const [error, setError] = useState("");

  async function handleChat() {
    if (!loggedIn) {
      router.push(loginPath(`/listing/${listingId}`));
      return;
    }
    setError("");
    await connect.run(async () => {
      const res = await getOrCreateThreadAction(sellerId, listingId);
      if (res.ok && res.threadId) {
        router.push(`/chat?thread=${res.threadId}`);
      } else {
        setError(res.message || "Không thể kết nối với người bán.");
      }
    });
  }

  return (
    <>
      <button
        type="button"
        disabled={loading}
        onClick={handleChat}
        className="inline-flex items-center gap-1.5 rounded-lg border border-action-primary bg-surface-brand px-4 py-2 text-sm font-semibold text-action-primary transition hover:bg-surface-brand-strong disabled:opacity-60"
      >
        💬 {loading ? "Đang kết nối..." : "Chat với người bán"}
      </button>
      {error && (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      )}
    </>
  );
}
