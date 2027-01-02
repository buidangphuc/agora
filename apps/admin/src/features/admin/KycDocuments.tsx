"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useEffect, useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { Button } from "@fe-platform/ui/adapters/Button";

import { viewKycDocumentAction } from "./kycActions";

const PICTURES = ["image/jpeg", "image/png"];
const LOAD_TIMEOUT_MS = 30_000;
const MAX_TIMER_MS = 2_147_483_647;

type Shown = { src: string; framed: boolean } | "failed" | null;

async function readDocument(url: string): Promise<Shown> {
  try {
    const res = await fetch(url, {
      cache: "no-store",
      credentials: "omit",
      referrerPolicy: "no-referrer",
      signal: AbortSignal.timeout(LOAD_TIMEOUT_MS),
    });
    if (!res.ok) return "failed";
    const blob = await res.blob();
    const framed = blob.type === "application/pdf";
    if (!framed && !PICTURES.includes(blob.type)) return "failed";
    return { src: URL.createObjectURL(blob), framed };
  } catch {
    return "failed";
  }
}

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
    shown: Shown;
  } | null>(null);
  const [error, setError] = useState("");
  const [expired, setExpired] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();
  const shown = revealed?.shown ?? null;
  const src = shown && shown !== "failed" ? shown.src : "";
  const expiresAt = revealed?.expiresAt ?? "";

  useEffect(() => {
    if (!src) return;
    return () => URL.revokeObjectURL(src);
  }, [src]);

  useEffect(() => {
    if (!expiresAt) return;
    const left = Date.parse(expiresAt) - Date.now();
    const timer = setTimeout(
      () => {
        setRevealed(null);
        setExpired(true);
      },
      Math.min(Math.max(left, 0), MAX_TIMER_MS),
    );
    return () => clearTimeout(timer);
  }, [expiresAt]);

  async function view(index: number) {
    if (pending) return;
    setError("");
    setExpired(false);
    setRevealed(null);
    const fd = new FormData();
    fd.set("submissionId", item.id);
    fd.set("index", String(index));
    await run(async () => {
      const res = await viewKycDocumentAction(fd);
      if (res.ok) {
        const { url, expiresAt } = res;
        setRevealed({ index, url, expiresAt, shown: null });
        const read = await readDocument(url);
        setRevealed((now) =>
          now?.url === url ? { ...now, shown: read } : now,
        );
      } else if (res.documentChanged) onChanged(res.error);
      else setError(res.error);
    });
  }

  function failed() {
    setRevealed((now) => now && { ...now, shown: "failed" });
  }

  return (
    <div className="space-y-1">
      <div className="flex flex-col items-start gap-2">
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
      {revealed && !changedError && shown && shown !== "failed" ? (
        shown.framed ? (
          <iframe
            key={shown.src}
            src={shown.src}
            title={`Tài liệu ${revealed.index + 1}`}
            className="h-96 w-80 min-w-64 max-w-full rounded-md border border-border-strong"
            onLoad={() => onOpened(revealed.index)}
          />
        ) : (
          <img
            key={shown.src}
            src={shown.src}
            alt={`Tài liệu ${revealed.index + 1}`}
            className="max-h-96 w-80 min-w-64 max-w-full rounded-md object-contain"
            onLoad={() => onOpened(revealed.index)}
            onError={failed}
          />
        )
      ) : null}
      {revealed && !changedError && shown === "failed" ? (
        <div className="flex items-center gap-2">
          <p role="alert" className="text-sm text-danger">
            Không mở được tài liệu.
          </p>
          <Button
            size="sm"
            variant="outline"
            disabled={pending}
            onClick={() => view(revealed.index)}
          >
            Thử lại
          </Button>
        </div>
      ) : null}
      {expired && !changedError ? (
        <output className="block text-sm text-text-secondary">
          Liên kết đã hết hạn. Hãy mở lại tài liệu.
        </output>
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
