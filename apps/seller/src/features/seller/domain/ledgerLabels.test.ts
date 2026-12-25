import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { ledgerStatusLabel, ledgerTypeLabel } from "./ledgerLabels";

const sets: [string, EnumType, (value: number) => string][] = [
  ["type", proto3.getEnumType(WalletTransactionType), ledgerTypeLabel],
  ["status", proto3.getEnumType(WalletEntryStatus), ledgerStatusLabel],
];

describe.each(sets)("ledger entry %s", (_name, type, label) => {
  const named = type.values.filter((v) => v.no !== 0);

  it("has its own Vietnamese label for every value of the contract", () => {
    const labels = named.map((v) => label(v.no));
    expect(new Set(labels).size).toBe(named.length);
    named.forEach((v, i) => {
      expect(labels[i]).not.toContain(v.name);
      expect(labels[i]).not.toContain(v.localName);
    });
  });

  it("shows a value that this build does not know as unknown", () => {
    expect(label(99)).toBe("Không xác định");
    expect(label(0)).toBe("Không xác định");
  });
});

it("names the clawback of a platform voucher", () => {
  expect(ledgerTypeLabel(WalletTransactionType.PLATFORM_VOUCHER_CLAWBACK)).toBe(
    "Thu hồi hỗ trợ mã giảm giá sàn",
  );
});
