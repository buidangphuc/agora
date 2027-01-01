import { Button } from "@fe-platform/ui/adapters/Button";
import React from "react";

export function QuoteFailure({ onRetry }: { onRetry: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <p role="alert" className="text-sm text-text-primary">
        Chưa tính được số tiền hoàn.
      </p>
      <Button size="sm" variant="outline" onClick={onRetry}>
        Thử lại
      </Button>
    </div>
  );
}
