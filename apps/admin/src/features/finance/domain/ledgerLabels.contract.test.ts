import { type EnumType, proto3 } from "@bufbuild/protobuf";
import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { describe, expect, it } from "vitest";
import { ledgerStatusLabel, ledgerTypeLabel } from "./ledgerLabels";

const sets: [EnumType, (value: number) => string][] = [
  [proto3.getEnumType(WalletTransactionType), ledgerTypeLabel],
  [proto3.getEnumType(WalletEntryStatus), ledgerStatusLabel],
];

describe("the wallet ledger of the admin app", () => {
  it("names every type and status", () => {
    for (const [type, label] of sets) {
      const named = type.values.filter((v) => v.no !== 0).map((v) => v.no);
      const labels = named.map((v) => label(v));
      expect(new Set(labels).size).toBe(named.length);
      expect(labels).not.toContain("Không xác định");
    }
  });
});
