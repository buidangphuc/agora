import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";

import { ShopsView } from "./ShopsView";

vi.mock("./actions", () => ({ setShopSuspensionAction: vi.fn() }));

afterEach(cleanup);

describe("ShopsView", () => {
  it("shows an unknown shop status as unknown and offers no action", () => {
    render(
      <ToastProvider>
        <ShopsView
          rows={[
            {
              shopId: "s-1",
              ownerId: "u-1",
              name: "Shop An",
              slug: "shop-an",
              province: 1,
              status: "",
              suspendReason: "",
            },
          ]}
          provinces={{ 1: "Hà Nội" }}
          nextCursor=""
          filters={{ query: "", ownerId: "", status: "", cursor: "" }}
          canSuspend
        />
      </ToastProvider>,
    );
    expect(screen.getByText("Không xác định")).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: /Tạm dừng|Mở lại/ }),
    ).toBeNull();
  });
});
