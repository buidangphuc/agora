"use client";

import { ErrorState } from "@fe-platform/ui/adapters/ErrorState";
import { useRouter } from "next/navigation";

export function ReadFailure({ text }: { text: string }) {
  const router = useRouter();
  return <ErrorState error={text} onRetry={() => router.refresh()} />;
}
