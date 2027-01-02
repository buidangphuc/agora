"use client";

import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { ErrorState } from "@fe-platform/ui/adapters/ErrorState";

export function FailureState({
  title,
  message,
  onRetry,
  className,
}: {
  title?: string;
  message: string;
  onRetry: () => void;
  className?: string;
}) {
  return (
    <ErrorState
      className={className}
      onRetry={onRetry}
      error={
        title ? (
          <>
            <span className="block font-semibold">{title}</span>
            <span className="block">{message}</span>
          </>
        ) : (
          message
        )
      }
    />
  );
}

export function ReadFailure(props: {
  title?: string;
  message: string;
  className?: string;
}) {
  const router = useRouter();
  const [, start] = useTransition();
  return (
    <FailureState {...props} onRetry={() => start(() => router.refresh())} />
  );
}
