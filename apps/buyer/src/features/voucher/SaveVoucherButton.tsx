"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useEffect, useState } from "react";

import { saveVoucherAction, unsaveVoucherAction } from "./actions";

export function SaveVoucherButton({
  voucherId,
  saved: savedOnPage,
}: {
  voucherId: string;
  saved: boolean;
}) {
  const [saved, setSaved] = useState(savedOnPage);
  const [error, setError] = useState("");
  const { isRunning, run } = useAsyncAction();

  useEffect(() => setSaved(savedOnPage), [savedOnPage]);

  async function toggle() {
    setError("");
    const next = !saved;
    const result = await run(() =>
      next ? saveVoucherAction(voucherId) : unsaveVoucherAction(voucherId),
    );
    if (!result.ok) return;
    if (result.value.ok) setSaved(next);
    else setError(result.value.error);
  }

  return (
    <span className="flex flex-col items-end gap-1">
      <Button
        variant={saved ? "secondary" : "outline"}
        size="sm"
        onClick={toggle}
        isLoading={isRunning}
        disabled={isRunning}
      >
        {saved ? "Đã lưu" : "Lưu"}
      </Button>
      {error && (
        <span role="alert" className="text-xs text-danger">
          {error}
        </span>
      )}
    </span>
  );
}
