import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { RETURN_WINDOW_DAYS, RETURN_WINDOW_TEXT } from "./returnWindow";

const orderConfig = readFileSync(
  join(
    __dirname,
    "../../../../contexts/ordering/order/internal/config/config.go",
  ),
  "utf8",
);
const productPage = readFileSync(
  join(__dirname, "../app/(shop)/listing/[id]/page.tsx"),
  "utf8",
);

function defaultReturnDays(source: string): number {
  const found = source.match(/env:"RETURN_WINDOW" default:"(\d+)h"/);
  if (!found) {
    throw new Error("default of RETURN_WINDOW not found");
  }
  return Number(found[1]) / 24;
}

describe("return window", () => {
  it("the page states the return window of order", () => {
    expect(RETURN_WINDOW_DAYS).toBe(defaultReturnDays(orderConfig));
    expect(RETURN_WINDOW_TEXT).toBe("15 ngày trả hàng");
    expect(productPage).toContain("{RETURN_WINDOW_TEXT}");
    expect(productPage).not.toMatch(/\d+ ngày[^<\n]*trả hàng/);
  });

  it("a missing default fails", () => {
    expect(() => defaultReturnDays("type Config struct{}")).toThrow(
      "default of RETURN_WINDOW not found",
    );
  });
});
