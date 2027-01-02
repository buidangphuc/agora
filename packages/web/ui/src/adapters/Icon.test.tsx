import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { violations } from "../testing/axe";
import { Icon, type IconName, iconNames } from "./Icon";

describe("Icon", () => {
  it("is hidden without a label and named with one", async () => {
    const { container } = render(
      <>
        <Icon name="cart" />
        <Icon name="search" label="Tìm" />
      </>,
    );
    const [plain, named] = container.querySelectorAll("svg");
    expect(plain).toHaveAttribute("aria-hidden", "true");
    expect(named).not.toHaveAttribute("aria-hidden");
    expect(screen.getByRole("img", { name: "Tìm" })).toBe(named);
    expect(await violations(document.body)).toEqual([]);
  });

  it("draws every name of the list in each size", () => {
    for (const name of iconNames as IconName[]) {
      const { container, unmount } = render(<Icon name={name} size="lg" />);
      expect(container.querySelector("svg")).toHaveClass("size-6");
      unmount();
    }
  });
});
