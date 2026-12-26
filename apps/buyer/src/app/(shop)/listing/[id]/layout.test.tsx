import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { Code, ConnectError } from "@connectrpc/connect";
import { getAccessFallbackHTTPStatus } from "next/dist/client/components/http-access-fallback/http-access-fallback";
import { describe, expect, it, vi } from "vitest";

import { getListing } from "@/lib/gateway/listings";

vi.unmock("next/navigation");
vi.mock("@/lib/gateway/listings", () => ({ getListing: vi.fn() }));

import { metadata as rootMetadata } from "../../../layout";
import ListingLayout from "./layout";
import { makeListing } from "./pdpFixtures";

const APP = join(__dirname, "../../..");

const renderLayout = (id: string) =>
  ListingLayout({ children: "PAGE", params: Promise.resolve({ id }) });

describe("listing layout", () => {
  it("SEO-5 a missing listing ends in a 404 and a known one renders the page", async () => {
    vi.mocked(getListing).mockResolvedValue(null);
    const error = await renderLayout("does-not-exist").catch((e) => e);
    expect(error).toBeInstanceOf(Error);
    expect(getAccessFallbackHTTPStatus(error)).toBe(404);

    vi.mocked(getListing).mockResolvedValue(makeListing({ id: "L" }));
    await expect(renderLayout("L")).resolves.toBe("PAGE");
  });

  it("a failed listing read rejects with its own error, not a 404", async () => {
    const outage = new ConnectError("listing is down", Code.Unavailable);
    vi.mocked(getListing).mockRejectedValue(outage);
    await expect(renderLayout("L")).rejects.toBe(outage);
  });

  it("SEO-5 no loading boundary above the layout sends a 200 before the 404", () => {
    expect(existsSync(join(APP, "(shop)/listing/[id]/loading.tsx"))).toBe(true);
    for (const dir of [".", "(shop)", "(shop)/listing"])
      expect(existsSync(join(APP, dir, "loading.tsx")), dir).toBe(false);
  });

  it("SEO-5 the 404 page keeps the default title and inherits no Open Graph tag or canonical", () => {
    expect(rootMetadata.title).toMatchObject({
      default: "Agora | Sàn thương mại điện tử",
    });
    for (const file of [
      "layout.tsx",
      "(shop)/layout.tsx",
      "(shop)/listing/not-found.tsx",
      "(shop)/listing/[id]/layout.tsx",
    ])
      expect(readFileSync(join(APP, file), "utf8"), file).not.toMatch(
        /openGraph|alternates|canonical|og:/,
      );
  });
});
