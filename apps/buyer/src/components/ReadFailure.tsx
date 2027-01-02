"use client";

import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { ErrorState } from "@fe-platform/ui/adapters/ErrorState";

export function FailureState({
  title,
  message,
  onRetry,
  retrying,
  className,
}: {
  title?: string;
  message: string;
  onRetry: () => void;
  retrying?: boolean;
  className?: string;
}) {
  return (
    <ErrorState
      className={className}
      onRetry={onRetry}
      retrying={retrying}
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
  const [pending, start] = useTransition();
  return (
    <FailureState
      {...props}
      retrying={pending}
      onRetry={() => start(() => router.refresh())}
    />
  );
}
