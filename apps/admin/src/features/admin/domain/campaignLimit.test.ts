import { expect, it } from "vitest";

import { parseCampaignDraft } from "./campaignForm";

const NOW = new Date("2026-11-01T00:00:00.000Z");

const draft = (perBuyerLimit: string) => ({
  listingId: "l-1",
  variantId: "",
  salePrice: "99000",
  stockCap: "50",
  perBuyerLimit,
  startsAt: "2026-11-01T08:00",
  endsAt: "2026-11-01T12:00",
});

it("an empty limit means none, a whole number above 0 is sent, anything else is refused", () => {
  expect(parseCampaignDraft(draft(" "), NOW)).toMatchObject({
    ok: true,
    value: { perBuyerLimit: 0 },
  });
  expect(parseCampaignDraft(draft("2"), NOW)).toMatchObject({
    ok: true,
    value: { perBuyerLimit: 2 },
  });
  for (const bad of ["0", "-1", "1.5", "hai"]) {
    expect(parseCampaignDraft(draft(bad), NOW)).toEqual({
      ok: false,
      errors: {
        perBuyerLimit:
          "Giới hạn mỗi người mua phải là số nguyên lớn hơn 0, hoặc để trống.",
      },
    });
  }
});
