import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = join(__dirname, "..");

const sources = readdirSync(ROOT, { recursive: true, encoding: "utf8" })
  .filter((p) => /\.tsx?$/.test(p) && !/\.test\.|(^|\/)(dev|test)\//.test(p))
  .map((p) => ({ path: p, text: readFileSync(join(ROOT, p), "utf8") }));

const holding = (pattern: RegExp) =>
  sources.filter((s) => pattern.test(s.text)).map((s) => s.path);

describe("buyer wording", () => {
  it("types no generic sentence of its own", () => {
    expect(holding(/["'`]Có lỗi xảy ra[^"'`]*["'`]/)).toEqual([]);
  });

  it("shows no developer words to a shopper", () => {
    expect(
      holding(/RAG AI|phân tích vector|KIẾN TRÚC HỆ THỐNG|Order #/),
    ).toEqual([]);
  });
});
