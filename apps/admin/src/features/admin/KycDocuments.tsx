"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { Button } from "@fe-platform/ui/adapters/Button";

import { viewKycDocumentAction } from "./kycActions";

function ChangedDocument({
  item,
  error,
}: {
  item: KycSubmissionView;
  error?: string;
}) {
  return error ? (
    <p role="alert" className="text-sm text-danger">
      {item.status === "PENDING"
        ? `${error} Chỉ có thể từ chối hồ sơ này.`
        : error}
    </p>
  ) : null;
}

export function KycDocumentCount({
  item,
  changedError,
}: {
  item: KycSubmissionView;
  changedError?: string;
}) {
  return (
    <div className="space-y-1">
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {`${item.documentCount} tài liệu`}
      </span>
      <ChangedDocument item={item} error={changedError} />
    </div>
  );
}

export function KycDocuments({
  item,
  changedError,
  onChanged,
  onOpened,
}: {
  item: KycSubmissionView;
  changedError?: string;
  onChanged: (error: string) => void;
  onOpened: (index: number) => void;
}) {
  const [revealed, setRevealed] = useState<{
    index: number;
    url: string;
    expiresAt: string;
    framed: boolean;
  } | null>(null);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function view(index: number) {
    if (pending) return;
    setError("");
    setRevealed(null);
    const fd = new FormData();
    fd.set("submissionId", item.id);
    fd.set("index", String(index));
    const result = await run(() => viewKycDocumentAction(fd));
    if (!result.ok) return;
    const res = result.value;
    if (res.ok)
      setRevealed({
        index,
        url: res.url,
        expiresAt: res.expiresAt,
        framed: false,
      });
    else if (res.documentChanged) onChanged(res.error);
    else setError(res.error);
  }

  return (
    <div className="space-y-1">
      <div className="flex flex-wrap gap-2">
        {Array.from({ length: item.documentCount }, (_, i) => i + 1).map(
          (n) => (
            <Button
              key={n}
              size="sm"
              variant="outline"
              disabled={pending}
              onClick={() => view(n - 1)}
            >
              {`Xem tài liệu ${n}`}
            </Button>
          ),
        )}
      </div>
      {revealed && !changedError ? (
        revealed.framed ? (
          <iframe
            key={revealed.url}
            src={revealed.url}
            title={`Tài liệu ${revealed.index + 1}`}
            className="h-96 w-80 max-w-full rounded-md border border-border-strong"
            onLoad={() => onOpened(revealed.index)}
          />
        ) : (
          <img
            key={revealed.url}
            src={revealed.url}
            alt={`Tài liệu ${revealed.index + 1}`}
            className="max-h-96 w-80 max-w-full rounded-md object-contain"
            onLoad={() => onOpened(revealed.index)}
            onError={() => setRevealed({ ...revealed, framed: true })}
          />
        )
      ) : null}
      {revealed && !changedError ? (
        <p className="text-sm">
          <a
            href={revealed.url}
            target="_blank"
            rel="noopener noreferrer"
            className="underline"
          >
            Mở tài liệu
          </a>{" "}
          <span className="text-text-secondary">
            Hết hạn lúc {formatVnSeconds(revealed.expiresAt)}
          </span>
        </p>
      ) : null}
      <ChangedDocument item={item} error={changedError} />
      {error ? (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}
