"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useRouter } from "next/navigation";

export function RetryRead() {
  const router = useRouter();
  return (
    <Button type="button" variant="secondary" onClick={() => router.refresh()}>
      Thử lại
    </Button>
  );
}
