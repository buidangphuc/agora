import {
  type CampaignDraft,
  type CampaignFieldErrors,
  parseCampaignDraft,
} from "@/features/admin/domain/campaignForm";
import type { UpdateCampaignInput } from "@/lib/gateway/campaigns";

export interface CampaignEditValues {
  salePrice: string;
  stockCap: string;
  perBuyerLimit: string;
  startsAt: string;
  endsAt: string;
}

export type CampaignEditErrors = Partial<
  Record<keyof CampaignEditValues, string>
>;

export type ParsedEdit =
  | { ok: true; value: UpdateCampaignInput }
  | { ok: false; errors: CampaignEditErrors };

const PLACEHOLDER_LISTING = "listing";

export function parseCampaignEdit(
  values: CampaignEditValues,
  now: Date = new Date(),
): ParsedEdit {
  const draft: CampaignDraft = {
    ...values,
    listingId: PLACEHOLDER_LISTING,
    variantId: "",
  };
  const parsed = parseCampaignDraft(draft, now);
  if (!parsed.ok) {
    const { salePrice, stockCap, perBuyerLimit, startsAt, endsAt } =
      parsed.errors as CampaignFieldErrors;
    return {
      ok: false,
      errors: { salePrice, stockCap, perBuyerLimit, startsAt, endsAt },
    };
  }
  const { salePrice, stockCap, perBuyerLimit, startsAt, endsAt } = parsed.value;
  return {
    ok: true,
    value: { salePrice, stockCap, perBuyerLimit, startsAt, endsAt },
  };
}
