import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  listCollectionItems,
  listCollections,
  listFavoriteIds,
} from "@/lib/gateway/engagement";
import { getListings } from "@/lib/gateway/listings";
import { getPrincipal } from "@/lib/gateway/session";

vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));
vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  useRouter: () => ({ push: vi.fn() }),
  usePathname: () => "/favorites",
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/engagement", () => ({
  listCollectionItems: vi.fn(),
  listCollections: vi.fn(),
  listFavoriteIds: vi.fn(),
}));
vi.mock("@/lib/gateway/listings", () => ({ getListings: vi.fn() }));
vi.mock("@/features/engagement/actions", () => ({
  createCollectionResultAction: vi.fn(),
}));

import FavoritesPage from "./page";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u", name: "t", scopes: [] });
  vi.mocked(listCollections).mockResolvedValue([
    { id: "c1", name: "Mua sau", itemCount: 1 },
  ] as never);
  const ids = { ids: ["l1"], nextCursor: "", total: 1 };
  vi.mocked(listFavoriteIds).mockResolvedValue(ids);
  vi.mocked(listCollectionItems).mockResolvedValue(ids);
  vi.mocked(getListings).mockResolvedValue(
    new Map([
      [
        "l1",
        {
          id: "l1",
          title: "SP l1",
          price: 1000,
          imageKeys: [],
          imageUrl: "",
        },
      ],
    ]) as never,
  );
});

describe("/favorites hearts", () => {
  it("starts every heart full", async () => {
    render(await FavoritesPage({}));
    expect(screen.getByRole("button", { name: "Bỏ thích" }).ariaPressed).toBe(
      "true",
    );
  });

  it("does not claim a heart for an item of a collection", async () => {
    render(
      await FavoritesPage({
        searchParams: Promise.resolve({ collection: "c1" }),
      }),
    );
    expect(screen.getByRole("button", { name: "Yêu thích" })).toBeTruthy();
  });
});
