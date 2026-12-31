import { describe, expect, it } from "vitest";

import { VOUCHER_STATE_TEXT, voucherState } from "./vouchers";

const NOW = new Date("2026-10-10T00:00:00Z");
const BEFORE = "2026-10-09T00:00:00Z";
const AFTER = "2026-10-11T00:00:00Z";

const base = {
  active: true,
  startsAt: BEFORE,
  endsAt: AFTER,
  used: 0,
  quota: 10,
};

describe("voucherState", () => {
  it.each([
    ["running", {}, "Đang chạy"],
    ["without limits", { startsAt: "", endsAt: "", quota: 0 }, "Đang chạy"],
    ["before its start", { startsAt: AFTER }, "Chưa bắt đầu"],
    ["with no use left", { used: 10 }, "Hết lượt"],
    ["at its end", { endsAt: NOW.toISOString(), used: 10 }, "Đã kết thúc"],
    ["stopped", { active: false, endsAt: BEFORE }, "Đã ngừng"],
  ])("reads a voucher %s", (_name, over, text) => {
    expect(VOUCHER_STATE_TEXT[voucherState({ ...base, ...over }, NOW)]).toBe(
      text,
    );
  });
});
