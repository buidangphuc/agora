"use client";

import { ActionError } from "@/components/ActionError";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { useState, useTransition } from "react";

import { trackEcommerce } from "@fe-platform/analytics";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createShareLinkAction } from "./actions";

/**
 * Create + copy a short share link for a listing. Wired to referral
 * SharingService through the gateway via a server action. Tiny by design.
 */
export function ShareButton({ id }: { id: string }) {
  const [shortCode, setShortCode] = useState<string | null>(null);
  const [pending, start] = useTransition();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  function shareLink(): string {
    const origin = typeof window !== "undefined" ? window.location.origin : "";
    return `${origin}/s/${shortCode}`;
  }

  function trackShare() {
    trackEcommerce("share", {
      items: [{ itemId: id }],
      properties: { method: "copy_link", content_type: "listing" },
    });
  }

  function share() {
    if (shortCode) {
      void navigator.clipboard?.writeText(shareLink());
      toast.success("✓ Đã sao chép liên kết.");
      trackShare();
      return;
    }
    setFailure("");
    start(async () => {
      const res = await createShareLinkAction(ShareTargetType.LISTING, id);
      if (res.ok && res.shortCode) {
        setShortCode(res.shortCode);
        void navigator.clipboard?.writeText(
          `${window.location.origin}/s/${res.shortCode}`,
        );
        toast.success("✓ Đã tạo & sao chép liên kết chia sẻ.");
        trackShare();
      } else {
        setFailure(res.message || GENERIC_ERROR_MESSAGE);
      }
    });
  }

  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2">
      <button
        type="button"
        onClick={share}
        disabled={pending}
        className="inline-flex min-h-touch items-center rounded-xl border border-border-strong bg-surface-card px-4 text-sm font-medium text-text-primary transition duration-150 hover:bg-surface-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring disabled:opacity-50"
      >
        {pending
          ? "Đang tạo..."
          : shortCode
            ? "📋 Sao chép liên kết"
            : "🔗 Chia sẻ"}
      </button>
      {shortCode && (
        <span className="max-w-44 truncate font-mono text-xs text-text-secondary">
          {shareLink()}
        </span>
      )}
      <ActionError message={failure} />
    </div>
  );
}
