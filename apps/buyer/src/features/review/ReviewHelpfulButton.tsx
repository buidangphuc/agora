"use client";

import { unstable_rethrow } from "next/navigation";

import { ActionError } from "@/components/ActionError";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { markReviewHelpfulAction } from "./actions";

/**
 * "Hữu ích" vote. Optimistic: the count goes up at once, then takes the
 * authoritative value from the action; on failure the count reverts and the
 * error shows under the button. Single use per mount (engagement dedupes per user).
 */
export function ReviewHelpfulButton({
  reviewId,
  listingId,
  initialCount,
}: {
  reviewId: string;
  listingId: string;
  initialCount: number;
}) {
  const [helpful, setHelpful] = useState(initialCount);
  const [voted, setVoted] = useState(false);
  const action = useAsyncAction();
  const pending = action.isRunning;
  const toast = useToast();

  const [failure, setFailure] = useState("");

  async function vote() {
    if (voted || pending) return;
    setVoted(true);
    setFailure("");
    setHelpful((c) => c + 1);
    await action.run(async () => {
      try {
        const res = await markReviewHelpfulAction(reviewId, listingId);
        if (res.ok) {
          if (res.data) setHelpful(res.data.helpfulCount);
        } else {
          setVoted(false);
          setHelpful(initialCount);
          setFailure(res.error);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        setVoted(false);
        setHelpful(initialCount);
        setFailure("Không ghi nhận được lượt hữu ích.");
      }
    });
  }

  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Button
        data-testid="review-helpful"
        variant="outline"
        size="sm"
        onClick={vote}
        disabled={voted || pending}
      >
        Hữu ích ({helpful})
      </Button>
      <ActionError message={failure} />
    </span>
  );
}
