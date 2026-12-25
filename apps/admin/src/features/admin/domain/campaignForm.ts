import { formatVnCampaignTime, parseVnDateTimeLocal } from "@/domain/dateTime";
import type { CreateCampaignInput } from "@/lib/gateway/campaigns";

export interface CampaignDraft {
  listingId: string;
  variantId: string;
  salePrice: string;
  stockCap: string;
  perBuyerLimit: string;
  startsAt: string;
  endsAt: string;
}

export type CampaignField = keyof CampaignDraft;

export type CampaignFieldErrors = Partial<Record<CampaignField, string>>;

export type ParsedCampaign =
  | { ok: true; value: CreateCampaignInput }
  | { ok: false; errors: CampaignFieldErrors };

export const EMPTY_DRAFT: CampaignDraft = {
  listingId: "",
  variantId: "",
  salePrice: "",
  stockCap: "",
  perBuyerLimit: "",
  startsAt: "",
  endsAt: "",
};

const MAX_ID_BYTES = 200;

function positiveInt(raw: string): number | null {
  const t = raw.trim();
  if (!/^\d+$/.test(t)) return null;
  const n = Number(t);
  return Number.isSafeInteger(n) && n > 0 ? n : null;
}

function idTooLong(id: string): boolean {
  return new TextEncoder().encode(id).length > MAX_ID_BYTES;
}

export function parseCampaignDraft(
  draft: CampaignDraft,
  now: Date = new Date(),
): ParsedCampaign {
  const errors: CampaignFieldErrors = {};
  const listingId = draft.listingId.trim();
  const variantId = draft.variantId.trim();
  if (!listingId) errors.listingId = "Nhập mã tin đăng.";
  else if (idTooLong(listingId)) errors.listingId = "Mã tin đăng quá dài.";
  if (idTooLong(variantId)) errors.variantId = "Mã phân loại quá dài.";

  const salePrice = positiveInt(draft.salePrice);
  if (salePrice === null) {
    errors.salePrice = "Giá flash sale phải là số nguyên lớn hơn 0.";
  }
  const stockCap = positiveInt(draft.stockCap);
  if (stockCap === null) {
    errors.stockCap = "Số lượng tối đa phải là số nguyên lớn hơn 0.";
  }

  const perBuyerLimit = draft.perBuyerLimit.trim()
    ? positiveInt(draft.perBuyerLimit)
    : 0;
  if (perBuyerLimit === null) {
    errors.perBuyerLimit =
      "Giới hạn mỗi người mua phải là số nguyên lớn hơn 0, hoặc để trống.";
  }

  const startsAt = parseVnDateTimeLocal(draft.startsAt);
  const endsAt = parseVnDateTimeLocal(draft.endsAt);
  if (!startsAt) errors.startsAt = "Chọn thời điểm bắt đầu.";
  if (!endsAt) errors.endsAt = "Chọn thời điểm kết thúc.";
  else if (startsAt && endsAt.getTime() <= startsAt.getTime()) {
    errors.endsAt = "Thời điểm kết thúc phải sau thời điểm bắt đầu.";
  } else if (endsAt.getTime() <= now.getTime()) {
    errors.endsAt = "Thời điểm kết thúc phải ở tương lai.";
  }

  if (
    Object.keys(errors).length > 0 ||
    salePrice === null ||
    stockCap === null ||
    perBuyerLimit === null ||
    !startsAt ||
    !endsAt
  ) {
    return { ok: false, errors };
  }
  return {
    ok: true,
    value: {
      listingId,
      variantId,
      salePrice,
      stockCap,
      perBuyerLimit,
      startsAt,
      endsAt,
    },
  };
}

export function perBuyerLimitText(limit: number): string {
  return limit > 0 ? String(limit) : "Không giới hạn";
}

export function formatCampaignTime(iso: string): string {
  if (!iso) return "Không giới hạn";
  return formatVnCampaignTime(iso) ?? "Không rõ";
}
