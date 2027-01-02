// @vitest-environment node
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const root = fileURLToPath(new URL("../..", import.meta.url));

const sources = readdirSync(root, { recursive: true, encoding: "utf8" })
  .filter((name) => name.endsWith(".tsx") && !name.endsWith(".test.tsx"))
  .map((name) => ({ name, text: readFileSync(join(root, name), "utf8") }));

const count = (text: string, pattern: RegExp) =>
  text.match(pattern)?.length ?? 0;

describe("seller lists", () => {
  it("every seller table stacks on a phone", () => {
    const tables = sources.filter(({ text }) => /<Table\b/.test(text));
    expect(tables.length).toBeGreaterThan(8);
    for (const { name, text } of tables) {
      expect(count(text, /^\s+stack$/gm), name).toBe(count(text, /<Table\b/g));
    }
  });

  it("every status on a list is a StatusTag", () => {
    for (const file of [
      "StatusTag.tsx",
      "AdCampaignTable.tsx",
      "PayoutHistoryCard.tsx",
      "WalletEntryTable.tsx",
      "marketing/FlashSaleTab.tsx",
      "marketing/VoucherTab.tsx",
      "verification/VerificationPanel.tsx",
    ]) {
      const found = sources.find(
        ({ name }) => name === join("features/seller", file),
      );
      expect(found?.text, file).toContain("<StatusTag");
      expect(found?.text, file).not.toContain("<Tag");
    }
  });
});
