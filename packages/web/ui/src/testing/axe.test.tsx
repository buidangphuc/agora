import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { violations } from "./axe";

afterEach(cleanup);

describe("violations", () => {
  const skippedLevel = (
    <main>
      <h1>Orders</h1>
      <h3>Items</h3>
    </main>
  );

  it("ignores a skipped heading level by default", async () => {
    const { baseElement } = render(skippedLevel);
    expect(await violations(baseElement)).toEqual([]);
  });

  it("reports a skipped heading level when the caller enables heading-order", async () => {
    const { baseElement } = render(skippedLevel);
    expect(await violations(baseElement, ["heading-order"])).toEqual([
      "heading-order: <h3>Items</h3>",
    ]);
  });
});
