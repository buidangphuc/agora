import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { FILTER_DEBOUNCE_MS, SellerFilterBar } from "./SellerFilterBar";

const replace = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }) }));

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

function stored(storage: Storage): string {
  return Array.from({ length: storage.length }, (_, i) => {
    const key = storage.key(i) ?? "";
    return `${key}=${storage.getItem(key)}`;
  }).join(";");
}

it("keeps the search text out of cookies and storage", () => {
  render(<SellerFilterBar basePath="/seller/orders" q="" />);
  fireEvent.change(screen.getByRole("searchbox"), {
    target: { value: "0901234567" },
  });
  act(() => {
    vi.advanceTimersByTime(FILTER_DEBOUNCE_MS);
  });
  expect(replace).toHaveBeenCalledWith("/seller/orders?q=0901234567");
  expect(document.cookie).not.toContain("0901234567");
  expect(stored(localStorage)).not.toContain("0901234567");
  expect(stored(sessionStorage)).not.toContain("0901234567");
});
