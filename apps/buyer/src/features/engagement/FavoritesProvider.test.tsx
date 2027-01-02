import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const {
  addFavoriteAction,
  removeFavoriteAction,
  savedListingIdsAction,
  push,
  toast,
} = vi.hoisted(() => ({
  addFavoriteAction: vi.fn(),
  removeFavoriteAction: vi.fn(),
  savedListingIdsAction: vi.fn(),
  push: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));
vi.mock("./actions", () => ({
  addFavoriteAction,
  removeFavoriteAction,
  savedListingIdsAction,
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => ({ push }),
  usePathname: () => "/search",
}));

import { FavoriteButton } from "./FavoriteButton";
import { FavoritesProvider, SavedListings } from "./FavoritesProvider";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const flush = () => act(async () => {});
const hearts = () => screen.getAllByRole("button");
const names = () => hearts().map((b) => b.getAttribute("aria-label"));
const pressed = () => hearts().map((b) => b.getAttribute("aria-pressed"));

beforeEach(() => {
  vi.clearAllMocks();
  savedListingIdsAction.mockResolvedValue([]);
  addFavoriteAction.mockResolvedValue(undefined);
  removeFavoriteAction.mockResolvedValue(undefined);
});

describe("saved hearts", () => {
  it("fills the hearts of saved listings with one read for the page", async () => {
    savedListingIdsAction.mockResolvedValue(["L1"]);
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" />
        <FavoriteButton id="L2" />
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    await flush();
    expect(savedListingIdsAction).toHaveBeenCalledTimes(1);
    expect(names()).toEqual(["Bỏ thích", "Yêu thích", "Bỏ thích"]);
    expect(pressed()).toEqual(["true", "false", "true"]);
  });

  it("is neutral until the ids are known and still saves on a click", async () => {
    savedListingIdsAction.mockReturnValue(new Promise(() => {}));
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    expect(pressed()).toEqual([null]);
    fireEvent.click(hearts()[0]);
    await flush();
    expect(addFavoriteAction).toHaveBeenCalledWith("L1");
    expect(pressed()).toEqual(["true"]);
  });

  it("leaves hearts empty and says nothing when the read fails", async () => {
    savedListingIdsAction.mockRejectedValue(new Error("down"));
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    await flush();
    expect(names()).toEqual(["Yêu thích"]);
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("sends a guest to the login, without a read, a call or a toast", async () => {
    window.history.replaceState(null, "", "/search?q=ao");
    render(
      <FavoritesProvider userId={null}>
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    fireEvent.click(hearts()[0]);
    await flush();
    expect(push).toHaveBeenCalledWith("/login?returnUrl=%2Fsearch%3Fq%3Dao");
    expect(savedListingIdsAction).not.toHaveBeenCalled();
    expect(addFavoriteAction).not.toHaveBeenCalled();
    expect(names()).toEqual(["Yêu thích"]);
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("changes all hearts of a listing at once and tells success after the answer", async () => {
    const answer = deferred<void>();
    addFavoriteAction.mockReturnValue(answer.promise);
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" initial={false} />
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    await flush();
    fireEvent.click(hearts()[0]);
    expect(names()).toEqual(["Bỏ thích", "Bỏ thích"]);
    expect(toast.success).not.toHaveBeenCalled();
    fireEvent.click(hearts()[1]);
    expect(removeFavoriteAction).not.toHaveBeenCalled();
    await act(async () => answer.resolve());
    expect(toast.success).toHaveBeenCalledTimes(1);
  });

  it("goes back in every heart when the call fails", async () => {
    const answer = deferred<void>();
    addFavoriteAction.mockReturnValue(answer.promise);
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" />
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    await flush();
    fireEvent.click(hearts()[0]);
    await act(async () => answer.reject(new Error("boom")));
    expect(names()).toEqual(["Yêu thích", "Yêu thích"]);
    expect(toast.success).not.toHaveBeenCalled();
    expect(screen.getAllByRole("alert")).toHaveLength(1);
  });

  it("puts back what the heart was, so that later ids still decide", async () => {
    const ids = deferred<string[]>();
    const answer = deferred<void>();
    savedListingIdsAction.mockReturnValue(ids.promise);
    addFavoriteAction.mockReturnValue(answer.promise);
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    fireEvent.click(hearts()[0]);
    await act(async () => answer.reject(new Error("boom")));
    expect(pressed()).toEqual([null]);
    await act(async () => ids.resolve(["L1"]));
    expect(names()).toEqual(["Bỏ thích"]);
  });

  it("starts the product page from its server value and shares it", async () => {
    savedListingIdsAction.mockResolvedValue([]);
    render(
      <FavoritesProvider userId="u1">
        <FavoriteButton id="L1" initial={true} />
        <FavoriteButton id="L1" />
      </FavoritesProvider>,
    );
    await flush();
    expect(names()).toEqual(["Bỏ thích", "Bỏ thích"]);
  });

  it("starts full every heart of a listing the page names as saved", () => {
    savedListingIdsAction.mockReturnValue(new Promise(() => {}));
    render(
      <FavoritesProvider userId="u1">
        <SavedListings ids={["L1"]}>
          <FavoriteButton id="L1" />
        </SavedListings>
      </FavoritesProvider>,
    );
    expect(pressed()).toEqual(["true"]);
  });

  it("forgets the hearts of one account when another signs in", async () => {
    savedListingIdsAction.mockResolvedValueOnce(["L1"]);
    const tree = (userId: string | null) => (
      <FavoritesProvider userId={userId}>
        <FavoriteButton id="L1" />
      </FavoritesProvider>
    );
    const view = render(tree("u1"));
    await flush();
    expect(names()).toEqual(["Bỏ thích"]);
    view.rerender(tree(null));
    expect(names()).toEqual(["Yêu thích"]);
  });

  it("drops a late answer of the account that left", async () => {
    const answer = deferred<void>();
    savedListingIdsAction.mockResolvedValueOnce([]);
    savedListingIdsAction.mockResolvedValueOnce(["L2"]);
    addFavoriteAction.mockReturnValue(answer.promise);
    const tree = (userId: string) => (
      <FavoritesProvider userId={userId}>
        <FavoriteButton id="L1" />
        <FavoriteButton id="L2" />
      </FavoritesProvider>
    );
    const view = render(tree("u1"));
    await flush();
    fireEvent.click(hearts()[0]);
    view.rerender(tree("u2"));
    await flush();
    expect(names()).toEqual(["Yêu thích", "Bỏ thích"]);
    await act(async () => answer.reject(new Error("boom")));
    expect(names()).toEqual(["Yêu thích", "Bỏ thích"]);
  });

  it("is at least 44 px to touch", () => {
    render(<FavoriteButton id="L1" initial={false} />);
    expect(hearts()[0].className).toContain("h-11");
    expect(hearts()[0].className).toContain("w-11");
  });
});
