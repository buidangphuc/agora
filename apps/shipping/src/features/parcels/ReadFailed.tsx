"use client";

import { ErrorState } from "@fe-platform/ui/adapters/ErrorState";
import { useRouter } from "next/navigation";

export function ReadFailed({
  text,
  retry = true,
}: {
  text: string;
  retry?: boolean;
}) {
  const router = useRouter();
  return (
    <ErrorState
      error={text}
      onRetry={retry ? () => router.refresh() : undefined}
    />
  );
}
