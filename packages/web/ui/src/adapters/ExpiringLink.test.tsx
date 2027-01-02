import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ExpiringLink } from "./ExpiringLink";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));

const signed = (n: number) =>
  `https://store.test/a.jpg?X-Amz-Expires=300&X-Amz-Signature=${n}`;

const picture = (href: string) => (
  <ExpiringLink href={href}>
    <img src={href} alt="Ảnh bằng chứng 1" />
  </ExpiringLink>
);

beforeEach(() => {
  vi.useFakeTimers();
  refresh.mockClear();
});
afterEach(() => vi.useRealTimers());

const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms));
const renew = () =>
  screen.queryByRole("button", { name: "Ảnh đã hết hạn xem. Tải lại" });

describe("ExpiringLink", () => {
  it("removes a signed picture when its link ends and asks for a new one", () => {
    const { rerender } = render(picture(signed(1)));
    wait(299_000);
    expect(screen.getByRole("img")).toBeInTheDocument();
    wait(1_000);
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();

    fireEvent.click(renew() as HTMLElement);
    expect(refresh).toHaveBeenCalledTimes(1);
    rerender(picture(signed(2)));
    expect(screen.getByRole("link")).toHaveAttribute("href", signed(2));
    expect(renew()).toBeNull();
  });

  it("removes a signed picture that the store no longer answers", () => {
    render(picture(signed(1)));
    fireEvent.error(screen.getByRole("img"));
    expect(screen.queryByRole("img")).toBeNull();
    expect(renew()).not.toBeNull();
  });

  it("keeps a public picture", () => {
    render(picture("https://store.test/public.jpg"));
    wait(3_600_000);
    fireEvent.error(screen.getByRole("img"));
    expect(screen.getByRole("img")).toBeInTheDocument();
  });
});
