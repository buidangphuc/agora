import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { repo } from "./lib.mjs";

const text = readFileSync(join(repo, "docs/frontend/gaps.md"), "utf8");
const lines = text.split("\n");
const tableLines = lines.filter((l) => l.startsWith("|"));
const rowIds = tableLines
  .map((l) => l.split("|")[1].trim())
  .filter((id) => /^G\d+$/.test(id));
const cellCount = (l) => l.replace(/^\||\|$/g, "").split(/(?<!\\)\|/).length;

describe("gaps.md", () => {
  it("V34 gaps removed: no row with id G9, G10 or G11", () => {
    for (const id of ["G9", "G10", "G11"]) {
      expect(rowIds).not.toContain(id);
    }
  });

  it("promotion-admin-campaigns gaps removed: no row with id G12, G13 or G14", () => {
    for (const id of ["G12", "G13", "G14"]) {
      expect(rowIds).not.toContain(id);
    }
  });

  it("seller-onboarding-ui gap removed: no row with id G15", () => {
    expect(rowIds).not.toContain("G15");
  });

  it("listing-batch-read gaps removed: no row with id G2 or G7", () => {
    for (const id of ["G2", "G7"]) {
      expect(rowIds).not.toContain(id);
    }
  });

  it("enabled-payment-methods gap removed: no row with id G6", () => {
    expect(rowIds).not.toContain("G6");
  });

  it("web-config-cleanup gap removed: no row with id G1", () => {
    expect(rowIds).not.toContain("G1");
  });

  it("small-leftovers gaps removed: no row with id G3 or G5", () => {
    for (const id of ["G3", "G5"]) {
      expect(rowIds).not.toContain(id);
    }
  });

  it("V35 other gaps untouched: row G4 remains", () => {
    expect(rowIds).toContain("G4");
  });

  it("V35 table format intact: every table row has the header cell count", () => {
    const expected = cellCount(tableLines[0]);
    for (const l of tableLines) {
      expect(cellCount(l)).toBe(expected);
    }
  });
});
