import { GENERIC_ERROR_MESSAGE } from "@fe-platform/contract/action-result";
import { useAsyncAction } from "@fe-platform/ui";
import { focusFirstError } from "@fe-platform/ui/adapters/focusFirstError";
import { useLeaveGuard } from "@fe-platform/ui/adapters/useLeaveGuard";
import { useEffect, useRef, useState } from "react";

import { trackAiInteraction } from "@/lib/analytics/ai";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import type { MagicApply } from "../MagicListingAssist";
import { type SellState, saveListingAction } from "../actions";
import { type SellField, validateListingFields } from "../domain/validation";
import { optionsOfCategory } from "../domain/variantOptions";
import { type VariantRow, deltaError, isSent, toDelta, toNumber } from "./rows";
import type { FormVariant, ListingDefaults } from "./types";

export const OTHER_BRAND = "__other";

const toWeight = (typed: string) => {
  const digits = typed.trim();
  if (digits === "") return undefined;
  return /^\d+$/.test(digits) ? Number(digits) : Number.NaN;
};

const holdsInput = (v: FormVariant) =>
  Boolean(v.sku?.trim()) || v.price !== undefined || v.stock !== undefined;

const initialSellState: SellState = { ok: false, message: "" };

export type ListingFormState = ReturnType<typeof useListingForm>;

export function useListingForm(
  listingId: string | undefined,
  defaults: ListingDefaults,
  uploading: boolean,
  imageKeys: string[],
  readOnly: boolean,
) {
  const [title, setTitle] = useState(defaults.title ?? "");
  const [categoryId, setCategoryId] = useState(defaults.categoryId ?? "");
  const [description, setDescription] = useState(defaults.description ?? "");
  const [brand, setBrand] = useState(
    defaults.brandCode || (defaults.brandOther ? OTHER_BRAND : ""),
  );
  const [brandOther, setBrandOther] = useState(defaults.brandOther ?? "");
  const [originCountry, setOriginCountry] = useState(
    defaults.originCountry ?? "",
  );
  const [weight, setWeight] = useState(
    defaults.weightGrams ? String(defaults.weightGrams) : "",
  );
  const sentBrandCode = brand === OTHER_BRAND ? "" : brand;
  const sentBrandOther = brand === OTHER_BRAND ? brandOther : "";
  const [price, setPrice] = useState(
    defaults.price !== undefined ? String(defaults.price) : "",
  );
  const [stock, setStock] = useState(
    defaults.stock !== undefined ? String(defaults.stock) : "",
  );
  const [currency, setCurrency] = useState(defaults.currency ?? "VND");
  const [status, setStatus] = useState(defaults.status ?? "published");
  // Rows carry a client key: a variant has no stable identity until saved.
  const nextRowKey = useRef(0);
  const newRowKey = () => `variant-${nextRowKey.current++}`;
  const toRows = (saved: FormVariant[]): VariantRow[] =>
    saved.map((v) => ({ key: v.id ?? newRowKey(), value: v }));
  const [rows, setRows] = useState<VariantRow[]>(() =>
    toRows(Array.isArray(defaults.variants) ? defaults.variants : []),
  );
  const sentVariants = rows
    .filter(isSent)
    .map(({ value: { name, ...v } }) => ({ ...v, options: v.options ?? [] }));
  const [stockDelta, setStockDelta] = useState("");
  const [variantDeltas, setVariantDeltas] = useState<Record<string, string>>(
    {},
  );
  const [variantDeltaTouched, setVariantDeltaTouched] = useState(false);
  const [touched, setTouched] = useState<Partial<Record<SellField, boolean>>>(
    {},
  );
  const [edited, setEdited] = useState<Partial<Record<SellField, boolean>>>({});
  const [state, setState] = useState<SellState>(initialSellState);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  const id = listingId ?? defaults.id ?? "";
  const isEdit = id !== "";
  const clientErrors = validateListingFields({
    title,
    price: toNumber(price),
    stock: toNumber(stock),
    stockDelta: isEdit ? toDelta(stockDelta) : undefined,
    categoryId,
    brandOther: sentBrandOther,
    brandOtherRequired: brand === OTHER_BRAND,
    weightGrams: toWeight(weight),
    variants: sentVariants,
  });
  const snapshotOf = (kept: VariantRow[]) =>
    JSON.stringify([
      title,
      categoryId,
      description,
      price,
      stock,
      stockDelta,
      currency,
      status,
      sentBrandCode,
      sentBrandOther,
      originCountry,
      weight,
      imageKeys,
      kept.map((r) => r.value),
      variantDeltas,
    ]);
  const snapshot = snapshotOf(rows);
  const [saved, setSaved] = useState<string | null>(snapshot);
  if (saved === null) {
    setSaved(snapshotOf(rows.filter((r) => isSent(r) || !holdsInput(r.value))));
  }
  useLeaveGuard(!readOnly && saved !== null && snapshot !== saved);

  const formRef = useRef<HTMLFormElement>(null);
  const alertRef = useRef<HTMLDivElement>(null);
  const [failures, setFailures] = useState(0);
  useEffect(() => {
    if (failures === 0 || !formRef.current) return;
    if (!focusFirstError(formRef.current)) alertRef.current?.focus();
  }, [failures]);
  const existingRows = rows.filter((r) => isEdit && r.value.id);
  const variantDeltaErrors: Record<string, string> = {};
  const variantStockDeltas: { variantId: string; delta: number }[] = [];
  for (const r of existingRows) {
    const delta = toDelta(variantDeltas[r.key] ?? "");
    const msg = deltaError(r.value.stock ?? 0, delta);
    if (msg) variantDeltaErrors[r.key] = msg;
    else if (delta !== 0) {
      variantStockDeltas.push({ variantId: r.value.id as string, delta });
    }
  }
  const stockAfter = toNumber(stock) + toDelta(stockDelta);

  /** Inline error of a field: client rule once touched, else the server's. */
  function errorOf(field: SellField): string | undefined {
    if (touched[field] && clientErrors[field]) return clientErrors[field];
    if (!edited[field]) return state.fieldErrors?.[field];
    return undefined;
  }

  const touch = (field: SellField) =>
    setTouched((prev) => ({ ...prev, [field]: true }));
  function change(field: SellField, apply: () => void) {
    apply();
    setEdited((prev) => ({ ...prev, [field]: true }));
  }

  // Magic Listing: fields the seller applied from the current draft, and
  // whether the one "edited" event of this draft was already reported.
  const magicApplied = useRef<{ fields: Set<string>; reported: boolean }>({
    fields: new Set(),
    reported: false,
  });
  function noteEdit(field: "title" | "description" | "price") {
    const m = magicApplied.current;
    if (m.reported || !m.fields.has(field)) return;
    m.reported = true;
    trackAiInteraction("magic_listing", "edited", listingId);
  }

  function startDraft() {
    magicApplied.current = { fields: new Set(), reported: false };
  }
  function applyDraft(v: MagicApply) {
    for (const f of ["title", "description", "price"] as const) {
      if (v[f] !== undefined) magicApplied.current.fields.add(f);
    }
    if (v.title !== undefined) change("title", () => setTitle(v.title ?? ""));
    if (v.description !== undefined) setDescription(v.description);
    if (v.price !== undefined) {
      change("price", () => setPrice(String(v.price)));
    }
  }

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (pending || uploading) return;
    if (
      Object.keys(clientErrors).length > 0 ||
      Object.keys(variantDeltaErrors).length > 0
    ) {
      setTouched({
        title: true,
        price: true,
        stock: true,
        stockDelta: true,
        categoryId: true,
        variantOptions: true,
        variantPrice: true,
        variantStock: true,
        variantSku: true,
        brandOther: true,
        weightGrams: true,
      });
      setVariantDeltaTouched(true);
      setFailures((n) => n + 1);
      return;
    }
    const formData = new FormData(e.currentTarget);
    const submitter = (e.nativeEvent as SubmitEvent).submitter;
    if (submitter?.getAttribute("value") === "save-draft") {
      formData.set("status", "draft");
      setStatus("draft");
    }
    const ran = await run(() => saveListingAction(state, formData));
    const next: SellState = ran.ok
      ? ran.value
      : {
          ok: false,
          message: GENERIC_ERROR_MESSAGE,
          error: GENERIC_ERROR_MESSAGE,
        };
    setState(next);
    setEdited({});
    if (next.ok && id) {
      setStock(String(stockAfter));
      setStockDelta("");
      if (next.variants) {
        const unfinished = rows.filter((r) => !isSent(r));
        setRows([...toRows(next.variants), ...unfinished]);
      }
      setVariantDeltas({});
      setVariantDeltaTouched(false);
    }
    if (!next.ok) {
      setFailures((n) => n + 1);
      return;
    }
    setSaved(null);
    if (!next.inReview) toast.success("Đã lưu");
  }

  function patchVariant(key: string, patch: Partial<FormVariant>) {
    setRows((prev) =>
      prev.map((r) =>
        r.key === key
          ? {
              ...r,
              value: { ...r.value, ...patch },
              picked: r.picked || patch.options !== undefined,
            }
          : r,
      ),
    );
  }

  function changeCategory(next: string) {
    setCategoryId(next);
    setRows((prev) =>
      prev.map((r) => ({
        ...r,
        value: {
          ...r.value,
          options: optionsOfCategory(r.value.options ?? [], next),
        },
        picked: isSent(r),
      })),
    );
  }

  return {
    formRef,
    alertRef,
    brand,
    setBrand,
    brandOther,
    setBrandOther,
    sentBrandCode,
    sentBrandOther,
    originCountry,
    setOriginCountry,
    weight,
    setWeight,
    id,
    isEdit,
    title,
    setTitle,
    categoryId,
    changeCategory,
    description,
    setDescription,
    price,
    setPrice,
    stock,
    setStock,
    stockDelta,
    setStockDelta,
    stockAfter,
    currency,
    setCurrency,
    status,
    setStatus,
    rows,
    setRows,
    newRowKey,
    patchVariant,
    sentVariants,
    variantDeltas,
    setVariantDeltas,
    variantDeltaTouched,
    setVariantDeltaTouched,
    variantDeltaErrors,
    variantStockDeltas,
    touched,
    touch,
    change,
    errorOf,
    edited,
    clientErrors,
    noteEdit,
    startDraft,
    applyDraft,
    state,
    pending,
    onSubmit,
  };
}
