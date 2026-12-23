"use client";

import { useRouter } from "next/navigation";

import { Button } from "@fe-platform/ui/adapters/Button";

export function LabelRetry() {
  const router = useRouter();
  return (
    <Button type="button" onClick={() => router.refresh()}>
      Thử lại
    </Button>
  );
}
