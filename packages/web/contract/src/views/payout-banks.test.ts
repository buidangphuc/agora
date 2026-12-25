import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { PAYOUT_BANKS, isPayoutBank, payoutBankName } from "./payout-banks";

const shared: { code: string; name: string }[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../../contracts/testdata/payout-banks.json"),
    "utf8",
  ),
);

describe("payout banks", () => {
  it("are the list that the payment service accepts", () => {
    const own = PAYOUT_BANKS.map((bank) => ({
      code: bank.value,
      name: bank.label,
    }));
    expect(own.sort((a, b) => a.code.localeCompare(b.code))).toEqual(shared);
  });

  it("name a known code and say that another one is unknown", () => {
    expect(payoutBankName("CTG")).toBe("VietinBank");
    expect(payoutBankName("XYZ")).toBe("Ngân hàng không xác định (XYZ)");
    expect(isPayoutBank("VBA")).toBe(true);
    expect(isPayoutBank("vba")).toBe(false);
  });
});
