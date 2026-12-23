import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ChatWithSellerButton } from "./ChatWithSellerButton";
import { getOrCreateThreadAction } from "./actions";

const push = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));
vi.mock("./actions", () => ({ getOrCreateThreadAction: vi.fn() }));

beforeEach(() => vi.clearAllMocks());

describe("ChatWithSellerButton", () => {
  it("[Every guard uses the helper] guest click navigates to an encoded login path", () => {
    render(
      <ChatWithSellerButton sellerId="s1" listingId="abc" loggedIn={false} />,
    );
    fireEvent.click(screen.getByRole("button"));
    expect(push).toHaveBeenCalledWith("/login?returnUrl=%2Flisting%2Fabc");
    expect(getOrCreateThreadAction).not.toHaveBeenCalled();
  });

  it("[Every guard uses the helper] guest click encodes a listing id with reserved characters", () => {
    render(
      <ChatWithSellerButton sellerId="s1" listingId="a b" loggedIn={false} />,
    );
    fireEvent.click(screen.getByRole("button"));
    expect(push).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/listing/a b")}`,
    );
  });

  it("refused thread shows an error and does not navigate", async () => {
    vi.mocked(getOrCreateThreadAction).mockResolvedValue({
      ok: false,
      message: "seller is not the owner of the listing",
    });
    render(<ChatWithSellerButton sellerId="s1" listingId="abc" loggedIn />);
    fireEvent.click(screen.getByRole("button"));
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "seller is not the owner of the listing",
      ),
    );
    expect(getOrCreateThreadAction).toHaveBeenCalledWith("s1", "abc");
    expect(push).not.toHaveBeenCalled();
  });
});
