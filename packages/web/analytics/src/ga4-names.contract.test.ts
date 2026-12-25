import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

import { ga4ToInternal, internalToGa4 } from "./map";
import type { GA4EventName, InternalEventType } from "./schema";

const names = Object.entries(
  JSON.parse(
    readFileSync(
      join(__dirname, "../../../../contracts/testdata/ga4-event-names.json"),
      "utf8",
    ),
  ),
) as [InternalEventType, GA4EventName][];

it.each(names)("%s is the GA4 event %s", (internal, ga4) => {
  expect(ga4ToInternal(ga4)).toBe(internal);
  expect(internalToGa4(internal)).toBe(
    internal === "purchase" ? undefined : ga4,
  );
});
