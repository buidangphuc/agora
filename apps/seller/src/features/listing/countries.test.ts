import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import { originOptions } from "./domain/countries";

const source = readFileSync(
  resolve(
    __dirname,
    "../../../../../contexts/catalog/listing/internal/listing/attributes.go",
  ),
  "utf8",
);

describe("origin countries", () => {
  it("offers exactly the codes the service accepts, Vietnam first", () => {
    const accepted = [
      ...source.split("const CountryCodes =")[1].matchAll(/[A-Z]{2}\b/g),
    ].map((m) => m[0]);
    const offered = originOptions();
    expect(offered.map((c) => c.code).sort()).toEqual([...accepted].sort());
    expect(offered[0]).toEqual({ code: "VN", name: "Việt Nam" });
    expect(offered.every((c) => c.name !== "")).toBe(true);
  });
});
