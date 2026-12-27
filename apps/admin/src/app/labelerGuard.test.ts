import { describe, expect, it } from "vitest";

import { guardPath } from "@/domain/areas";

const labelerMayOpen = (p: string) => guardPath(p, ["eval.label"]) === "allow";

describe("labeler route guard", () => {
  it.each([
    "/login",
    "/change-password",
    "/_next/static/x.js",
    "/_next/image",
    "/favicon.ico",
    "/label",
  ])(
    "leaves exempt routes reachable for a labeler (Labeling UI: Exempt routes stay reachable for a labeler) %s",
    (p) => {
      expect(labelerMayOpen(p)).toBe(true);
    },
  );

  it.each([
    "/",
    "/admin",
    "/admin/listings",
    "/admin/users",
    "/admin/eval/batches",
    "/api/admin/metrics",
    "/login/../admin",
    "/loginx",
    "/change-password/x",
    "/labelx",
    "/forbidden-other",
  ])(
    "refuses every other route for a labeler (Labeling UI: A labeler opening an admin page is refused) %s",
    (p) => {
      expect(labelerMayOpen(p)).toBe(false);
    },
  );
});
