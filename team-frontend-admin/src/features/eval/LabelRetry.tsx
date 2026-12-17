"use client";

import { useRouter } from "next/navigation";

import { Button } from "@/components/ui/Button";

export function LabelRetry() {
  const router = useRouter();
  return (
    <Button type="button" onClick={() => router.refresh()}>
      Thử lại
    </Button>
  );
}
