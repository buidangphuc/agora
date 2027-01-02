"use client";

import { unstable_rethrow } from "next/navigation";

import { useRef, useState } from "react";

import type { ViewListing } from "@/lib/gateway/listings";
import type {
  OfferChange,
  OfferResultView,
} from "@/lib/gateway/listings-offers";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { MoneyField } from "@fe-platform/ui/adapters/MoneyField";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useLeaveGuard } from "@fe-platform/ui/adapters/useLeaveGuard";
import {
  MAX_OFFER_CHANGES,
  NO_ANSWER_MESSAGE,
  type OfferDraft,
  type OfferMessage,
  type OfferRow,
  offerKey,
  offerRows,
  readDraft,
  refusalMessage,
  savedMessage,
} from "./domain/offerEdit";
import { type OfferSaveResult, updateOffersAction } from "./offerActions";

interface Save {
  key: string;
  changes: OfferChange[];
}

type Stored = Record<string, { price: number; stock: number }>;

const NO_ANSWER: OfferSaveResult = {
  ok: false,
  error: NO_ANSWER_MESSAGE,
  unanswered: true,
};

function without<T>(record: Record<string, T>, keys: string[]) {
  return Object.fromEntries(
    Object.entries(record).filter(([key]) => !keys.includes(key)),
  );
}

const priceValue = (v: string | number) => (v === "" ? null : Number(v));

/**
 * Price and stock of the products of the page and of their variants as inputs,
 * saved in one call with one result per row. A save without an answer locks the
 * inputs until the same save is answered: it may have been applied already.
 */
export function QuickEditTable({
  items,
  onClose,
}: { items: ViewListing[]; onClose: () => void }) {
  const [drafts, setDrafts] = useState<Record<string, OfferDraft>>({});
  const [refused, setRefused] = useState<Record<string, OfferMessage>>({});
  const [saved, setSaved] = useState<Record<string, string>>({});
  const [stored, setStored] = useState<Stored>({});
  const [shownItems, setShownItems] = useState(items);
  const [error, setError] = useState("");
  const [unanswered, setUnanswered] = useState(false);
  const current = useRef<Save | null>(null);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  if (items !== shownItems) {
    setShownItems(items);
    setStored({});
  }

  const rows = offerRows(items).map((row) => ({ ...row, ...stored[row.key] }));
  const read = new Map(
    rows.map((row) => [row.key, readDraft(row, drafts[row.key])]),
  );
  const states = [...read.values()];
  const changes = states.flatMap(({ change }) => change ?? []);
  const wrong = states.some((s) => s.priceError || s.stockError);
  const tooMany = changes.length > MAX_OFFER_CHANGES;
  const dirty = changes.length > 0 || wrong;
  const locked = pending || unanswered;
  useLeaveGuard(dirty || locked);

  function edit(row: OfferRow, patch: OfferDraft) {
    setDrafts((prev) => ({
      ...prev,
      [row.key]: { ...prev[row.key], ...patch },
    }));
    setRefused((prev) => without(prev, [row.key]));
    setSaved((prev) => without(prev, [row.key]));
  }

  function discard() {
    setDrafts({});
    setRefused({});
    setError("");
  }

  function show(results: OfferResultView[], sent: OfferChange[]) {
    const done: string[] = [];
    const nextStored: Stored = {};
    const nextRefused: Record<string, OfferMessage> = {};
    const nextSaved: Record<string, string> = {};
    results.forEach((result, i) => {
      const key = offerKey(result.listingId, result.variantId);
      if (result.status !== "not_found") {
        nextStored[key] = { price: result.price, stock: result.stock };
      }
      const refusal = refusalMessage(result);
      if (refusal) {
        nextRefused[key] = refusal;
      } else {
        done.push(key);
        nextSaved[key] = savedMessage(sent[i], result);
      }
    });
    setStored((prev) => ({ ...prev, ...nextStored }));
    setDrafts((prev) => without(prev, done));
    setRefused(nextRefused);
    setSaved(nextSaved);
    const left = results.length - done.length;
    if (left === 0) toast.success(`Đã lưu ${done.length} dòng.`);
    else setError(`Đã lưu ${done.length} dòng, ${left} dòng chưa lưu.`);
  }

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (pending) return;
    if (!unanswered) {
      if (wrong || tooMany || changes.length === 0) return;
      current.current = { key: crypto.randomUUID(), changes };
    }
    const sent = current.current;
    if (!sent) return;
    setError("");
    const ran = await run(() =>
      updateOffersAction(sent.key, sent.changes).catch((thrown) => {
        unstable_rethrow(thrown);
        return NO_ANSWER;
      }),
    );
    if (!ran.ok) return;
    const answer = ran.value;
    if (answer.ok) {
      setUnanswered(false);
      show(answer.results, sent.changes);
      return;
    }
    setUnanswered(answer.unanswered === true);
    setError(answer.error);
  }

  const columns: TableColumn<OfferRow>[] = [
    {
      key: "product",
      title: "Sản phẩm",
      sticky: true,
      render: (row) =>
        row.variantId ? (
          <p className="min-w-40 pl-4 text-text-secondary">
            {row.listing.variants.find((v) => v.id === row.variantId)?.name}
          </p>
        ) : (
          <p className="line-clamp-2 min-w-40 font-semibold text-text-primary">
            {row.listing.title}
          </p>
        ),
    },
    {
      key: "price",
      title: "Giá bán",
      render: (row) => {
        const refusal = refused[row.key];
        return (
          <MoneyField
            label="Giá"
            aria-label={`Giá của ${row.name}`}
            value={priceValue(drafts[row.key]?.price ?? row.price)}
            disabled={locked || row.locked}
            helperText={row.variantId ? "0 = theo giá sản phẩm" : undefined}
            error={
              read.get(row.key)?.priceError ??
              (refusal?.field === "price" ? refusal.text : undefined)
            }
            onValueChange={(v) =>
              edit(row, { price: v === null ? "" : String(v) })
            }
          />
        );
      },
    },
    {
      key: "stock",
      title: "Kho",
      render: (row) => {
        const refusal = refused[row.key];
        return (
          <Input
            label="Kho"
            aria-label={`Kho của ${row.name}`}
            type="number"
            min={0}
            value={drafts[row.key]?.stock ?? row.stock}
            disabled={locked || row.locked}
            error={
              read.get(row.key)?.stockError ??
              (refusal?.field === "stock" ? refusal.text : undefined)
            }
            onChange={(e) => edit(row, { stock: e.target.value })}
          />
        );
      },
    },
    {
      key: "result",
      title: "Kết quả",
      render: (row) => {
        const state = read.get(row.key);
        const refusal = refused[row.key];
        const changed = state?.change || state?.priceError || state?.stockError;
        return (
          <div className="min-w-32 space-y-1">
            {changed && <Tag color="warning">Đã sửa</Tag>}
            {saved[row.key] && <Tag color="success">{saved[row.key]}</Tag>}
            {refusal && !refusal.field && (
              <p className="text-sm text-danger">{refusal.text}</p>
            )}
            {row.locked && (
              <p className="text-sm text-text-secondary">
                Sản phẩm đang bị khóa hoặc tạm ẩn.
              </p>
            )}
          </div>
        );
      },
    },
  ];

  return (
    <form noValidate onSubmit={save}>
      <Table
        caption="Sửa nhanh giá và kho"
        columns={columns}
        dataSource={rows}
        rowKey="key"
        stack
      />
      <div className="sticky bottom-0 z-20 space-y-3 border-t border-border-subtle bg-surface-card px-4 py-3 sm:px-6">
        {error && <Alert type="error" description={error} />}
        <div className="flex flex-wrap items-center justify-end gap-3">
          <p className="mr-auto text-sm text-text-secondary">
            {tooMany
              ? `Mỗi lần lưu tối đa ${MAX_OFFER_CHANGES} dòng, bạn đã sửa ${changes.length}.`
              : `Đã sửa ${changes.length} dòng trên trang này.`}
          </p>
          {!unanswered &&
            (dirty ? (
              <Button variant="outline" disabled={pending} onClick={discard}>
                Bỏ thay đổi
              </Button>
            ) : (
              <Button variant="outline" disabled={pending} onClick={onClose}>
                Đóng
              </Button>
            ))}
          <Button
            type="submit"
            isLoading={pending}
            disabled={!unanswered && (!dirty || wrong || tooMany)}
          >
            {unanswered ? "Gửi lại" : "Lưu thay đổi"}
          </Button>
        </div>
      </div>
    </form>
  );
}
