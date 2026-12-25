"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { formatPrice } from "@/components/ui/format";
import { trackAiInteraction } from "@/lib/analytics/ai";
import type { ViewMagicListing } from "@/lib/gateway/ai";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Spin } from "@fe-platform/ui/adapters/Spin";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { magicListingAction } from "./actions";

export interface MagicApply {
  title?: string;
  description?: string;
  price?: number;
}

/**
 * Magic Listing assist: asks ai for a suggestion from the current title
 * and category, shows it in a card and changes the form only when the seller
 * applies a field ("Áp dụng") or all of them. It never reads or writes inputs
 * itself and never overwrites anything on its own.
 */
export function MagicListingAssist({
  title,
  categoryId,
  listingId,
  onDraft,
  onApply,
}: {
  title: string;
  categoryId: string;
  listingId?: string;
  /** Called when a new draft arrives, before it is shown. */
  onDraft?: () => void;
  onApply: (values: MagicApply) => void;
}) {
  const [suggestion, setSuggestion] = useState<ViewMagicListing | null>(null);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  async function generate() {
    setError("");
    const ran = await run(() => magicListingAction(title, categoryId));
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok && res.data) {
      setSuggestion(res.data);
      onDraft?.();
      track("shown", res.data);
      return;
    }
    const message = res.ok ? "AI chưa có gợi ý cho sản phẩm này." : res.error;
    setError(message);
    toast.error(message);
  }

  function apply(values: MagicApply) {
    onApply(values);
    track("accepted", suggestion);
  }

  function track(action: "shown" | "accepted", s: ViewMagicListing | null) {
    try {
      trackAiInteraction("magic_listing", action, listingId, {
        impressionId: s?.requestId ?? "",
        modelVersion: s?.modelVersion ?? "",
      });
    } catch {
      // analytics must never break the assist
    }
  }

  const s = suggestion;
  const price = s && s.suggestedPriceMin > 0 ? s.suggestedPriceMin : undefined;

  return (
    <Card>
      <CardContent>
        <div className="space-y-4">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h2 className="text-base font-semibold text-text-primary">
                Gợi ý bằng AI
              </h2>
              <p className="mt-0.5 text-xs text-text-secondary">
                Nhập tên sản phẩm rồi nhận gợi ý tiêu đề, mô tả và giá. Bạn chọn
                phần nào muốn áp dụng.
              </p>
            </div>
            <Button
              variant="outline"
              onClick={generate}
              isLoading={pending}
              disabled={title.trim() === ""}
            >
              Tạo gợi ý
            </Button>
          </div>

          {error && (
            <Alert
              type="error"
              description={error}
              action={
                <Button
                  size="sm"
                  variant="outline"
                  onClick={generate}
                  isLoading={pending}
                >
                  Thử lại
                </Button>
              }
            />
          )}

          {pending && <Spin tip="Đang tạo gợi ý..." />}

          {s && !pending && (
            <div
              className="space-y-3 rounded-xl border border-border-subtle bg-surface-muted p-4"
              data-testid="magic-suggestion"
            >
              {s.generatedTitle && (
                <SuggestionRow
                  label="Tiêu đề"
                  value={s.generatedTitle}
                  onApply={() => apply({ title: s.generatedTitle })}
                />
              )}
              {s.generatedDescription && (
                <SuggestionRow
                  label="Mô tả"
                  value={s.generatedDescription}
                  multiline
                  onApply={() => apply({ description: s.generatedDescription })}
                />
              )}
              {price === undefined ? (
                <p className="text-sm text-text-secondary">
                  Chưa đủ sản phẩm tương tự để gợi ý giá
                </p>
              ) : (
                <SuggestionRow
                  label="Khoảng giá gợi ý"
                  note={`Dựa trên ${s.comparableCount} sản phẩm tương tự`}
                  valueTestId="magic-price-range"
                  value={`${formatPrice(s.suggestedPriceMin)} - ${formatPrice(
                    s.suggestedPriceMax,
                  )}`}
                  applyLabel="Áp dụng giá thấp nhất"
                  onApply={() => apply({ price })}
                />
              )}
              {s.highlightTags.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {s.highlightTags.map((t) => (
                    <Tag key={t}>{t}</Tag>
                  ))}
                </div>
              )}
              <Button
                size="sm"
                onClick={() =>
                  apply({
                    title: s.generatedTitle || undefined,
                    description: s.generatedDescription || undefined,
                    price,
                  })
                }
              >
                Áp dụng tất cả
              </Button>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  );
}

function SuggestionRow({
  label,
  value,
  note,
  valueTestId,
  multiline = false,
  applyLabel = "Áp dụng",
  onApply,
}: {
  label: string;
  value: string;
  note?: string;
  valueTestId?: string;
  multiline?: boolean;
  applyLabel?: string;
  onApply: () => void;
}) {
  return (
    <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
      <div className="min-w-0">
        <p className="text-xs font-medium text-text-secondary">{label}</p>
        <p
          data-testid={valueTestId}
          className={`mt-0.5 text-sm text-text-primary ${
            multiline ? "whitespace-pre-line" : ""
          }`}
        >
          {value}
        </p>
        {note && <p className="mt-0.5 text-xs text-text-secondary">{note}</p>}
      </div>
      <Button
        size="sm"
        variant="outline"
        onClick={onApply}
        aria-label={`${applyLabel}: ${label}`}
      >
        {applyLabel}
      </Button>
    </div>
  );
}
