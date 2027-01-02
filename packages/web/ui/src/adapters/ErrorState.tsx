import React from "react";
import { Alert } from "./Alert";
import { Button } from "./Button";

export interface ErrorStateProps {
  /** Error message; the state renders only when set. */
  error: React.ReactNode;
  /** Retry handler. Without it no retry button is shown. */
  onRetry?: () => void;
  retrying?: boolean;
  requestId?: string;
  className?: string;
}

/**
 * Shared error state of the data components (Table, Timeline, Descriptions,
 * Statistic): an inline error Alert with the request id and a retry action.
 */
export function ErrorState({
  error,
  onRetry,
  retrying,
  requestId,
  className,
}: ErrorStateProps) {
  return (
    <div className={className}>
      <Alert
        type="error"
        description={
          requestId ? (
            <>
              <span className="block">{error}</span>
              <span className="block break-all">Mã yêu cầu: {requestId}</span>
            </>
          ) : (
            error
          )
        }
        action={
          onRetry ? (
            <Button
              size="sm"
              variant="outline"
              isLoading={retrying}
              onClick={onRetry}
            >
              Thử lại
            </Button>
          ) : undefined
        }
      />
    </div>
  );
}
