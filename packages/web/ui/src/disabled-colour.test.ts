import { readFileSync, readdirSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { components } from "@fe-platform/tokens";
import { describe, expect, it } from "vitest";

const repo = join(dirname(fileURLToPath(import.meta.url)), "../../../..");

function tokenPaths(node: unknown, path: string): string[] {
  if (typeof node === "string") {
    return node.includes("text-text-disabled") ? [path] : [];
  }
  return Object.entries(node as object).flatMap(([key, child]) =>
    tokenPaths(child, path ? `${path}.${key}` : key),
  );
}

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /(?<!\.test)\.tsx?$/.test(entry.name) ? [path] : [];
  });
}

describe("the disabled text colour carries no information", () => {
  it("is used by the class maps only for disabled and decorative parts", () => {
    expect(tokenPaths(components, "").sort()).toEqual([
      "breadcrumb.separator",
      "empty.image",
      "image.empty",
      "input.fill.disabled",
      "pagination.disabled",
      "pagination.gap",
    ]);
  });

  it("is used by the apps only for disabled controls and icons", () => {
    const found = ["admin", "buyer", "seller", "shipping"]
      .flatMap((app) => sources(join(repo, "apps", app, "src")))
      .flatMap((path) =>
        readFileSync(path, "utf8")
          .split("\n")
          .filter((line) =>
            line
              .replaceAll("placeholder:text-text-disabled", "")
              .includes("text-text-disabled"),
          )
          .map(() => relative(repo, path)),
      );
    expect(found.sort()).toEqual([
      "apps/buyer/src/features/listing/ListingCard.tsx",
      "apps/buyer/src/features/order/PlaceOrderForm.tsx",
      "apps/buyer/src/features/search/CompactPagination.tsx",
      "apps/buyer/src/features/search/SearchBar.tsx",
      "apps/seller/src/features/seller/SellerPagination.tsx",
    ]);
  });
});
