import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

import {
  findWard,
  loadAdminUnits,
  loadLegacyUnits,
  plainText,
  unitName,
} from "./admin-units";
import { Province } from "./generated/platform/identity/v1/province_pb";

const read = (name: string) =>
  JSON.parse(
    readFileSync(
      join(__dirname, `../../../../contracts/admin-units/${name}`),
      "utf8",
    ),
  );

describe("administrative units", () => {
  it("are the files of the contract", async () => {
    expect(await loadAdminUnits()).toEqual(read("units.json").provinces);
    expect(await loadLegacyUnits()).toEqual(read("legacy.json").provinces);
  });

  it("have a province of the contract for every code", async () => {
    const codes = (await loadAdminUnits()).map((p) => Number(p.code));
    const known = Object.values(Province).filter(
      (v) => typeof v === "number" && v !== Province.UNSPECIFIED,
    );
    expect(codes).toEqual(known);
  });

  it("have a region for every province", async () => {
    const regions = (await loadAdminUnits()).map((p) => p.region);
    const count = (region: string) =>
      regions.filter((r) => r === region).length;
    expect(["north", "central", "south"].map(count)).toEqual([15, 11, 8]);
  });

  it("finds a ward with its province", async () => {
    const units = await loadAdminUnits();
    const found = findWard(units, "00004");
    expect(found?.province.name).toBe("Hà Nội");
    expect(found && unitName(found.ward)).toBe("Phường Ba Đình");
    expect(findWard(units, "99999")).toBeUndefined();
    expect(findWard(units, "")).toBeUndefined();
  });

  it("compares names without accents, case and double spaces", () => {
    expect(plainText("  Đắk  LẮK ")).toBe("dak lak");
    expect(plainText("Thừa Thiên - Huế")).toBe("thua thien - hue");
    expect(plainText("Hoà".normalize("NFD"))).toBe("hoa");
  });

  it("loads the files on demand and never with the module", () => {
    const source = readFileSync(join(__dirname, "admin-units.ts"), "utf8");
    expect(source).not.toMatch(/^import[^(]*\.json/m);
  });
});
