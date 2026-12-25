import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";

import { LinkButton } from "./LinkButton";

it("renders a link with the look of a button", () => {
  render(<LinkButton href="/seller/new">Đăng bán</LinkButton>);
  const link = screen.getByRole("link", { name: "Đăng bán" });
  expect(link.getAttribute("href")).toBe("/seller/new");
});
