import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { BottomBar } from "./BottomBar";

const height = () =>
  document.documentElement.style.getPropertyValue("--bottom-bar-height");

afterEach(() => vi.restoreAllMocks());

describe("BottomBar", () => {
  it("publishes its height on the root while it is drawn", () => {
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(96);
    const view = render(
      <BottomBar action={<button type="button">Mua</button>} />,
    );
    expect(height()).toBe("96px");
    view.unmount();
    expect(height()).toBe("");
  });

  it("shows the reason before the action", async () => {
    render(
      <BottomBar
        summary={<p>Tổng 100.000đ</p>}
        reason="Hãy chọn sản phẩm để mua"
        action={
          <button type="button" disabled>
            Mua
          </button>
        }
      />,
    );
    const reason = screen.getByRole("status");
    expect(reason).toHaveTextContent("Hãy chọn sản phẩm để mua");
    expect(
      reason.compareDocumentPosition(screen.getByRole("button")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByText("Tổng 100.000đ")).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });

  it("is fixed only below lg and keeps the safe area", () => {
    render(<BottomBar action={<button type="button">Mua</button>} />);
    const bar = screen.getByTestId("bottom-bar");
    expect(bar).toHaveClass(
      "fixed",
      "bottom-0",
      "z-bar",
      "pb-safe",
      "lg:hidden",
    );
  });
});

describe("BottomBar for a page that reserves the room itself", () => {
  it("takes its test id and leaves out the spacer", () => {
    const { container } = render(
      <BottomBar testId="buy-bar" spacer={false} action={<span>Mua</span>} />,
    );
    expect(container.firstElementChild).toHaveAttribute(
      "data-testid",
      "buy-bar",
    );
    expect(container.children).toHaveLength(1);
  });
});
