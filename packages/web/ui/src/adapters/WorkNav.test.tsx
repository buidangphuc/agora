import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { WorkNav, type WorkNavGroup } from "./WorkNav";
import { WORK_NAV_COOKIE, currentHref, isWorkNavFolded } from "./workNavState";

const path = vi.hoisted(() => ({ value: "/admin/payouts/7" }));
vi.mock("next/navigation", () => ({ usePathname: () => path.value }));

const groups: WorkNavGroup[] = [
  { items: [{ href: "/admin", label: "Tổng quan", icon: "home" }] },
  {
    name: "Tiền",
    items: [
      { href: "/admin/payouts", label: "Chi trả", icon: "wallet", count: 120 },
      { href: "/admin/refunds", label: "Hoàn tiền", icon: "refresh" },
    ],
  },
];

const draw = (defaultFolded?: boolean) =>
  render(
    <WorkNav
      label="Quản trị"
      title="Agora"
      groups={groups}
      defaultFolded={defaultFolded}
    />,
  );

afterEach(() => {
  document.cookie = `${WORK_NAV_COOKIE}=; path=/; max-age=0`;
});

describe("WorkNav", () => {
  it("marks only the link of the longest matching path", async () => {
    draw();
    const current = screen
      .getAllByRole("link")
      .filter((a) => a.getAttribute("aria-current") === "page");
    expect(current.map((a) => a.getAttribute("href"))).toEqual([
      "/admin/payouts",
    ]);
    expect(screen.getByRole("list", { name: "Tiền" })).toBeInTheDocument();
    expect(screen.getByText("99+")).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });

  it("marks the link of the path the caller names", () => {
    render(
      <WorkNav
        label="Quản trị"
        title="Agora"
        groups={groups}
        pathname="/admin/refunds"
      />,
    );
    expect(screen.getByRole("link", { current: "page" })).toHaveAccessibleName(
      "Hoàn tiền",
    );
  });

  it("matches whole segments and ignores a query", () => {
    const hrefs = ["/a", "/a/b?tab=1", "/ab"];
    expect(currentHref(hrefs, "/ab")).toBe("/ab");
    expect(currentHref(hrefs, "/a/b/c")).toBe("/a/b?tab=1");
    expect(currentHref(hrefs, "/a/bc")).toBe("/a");
    expect(currentHref(hrefs, "/x")).toBeUndefined();
  });

  it("folds, keeps the names and writes the cookie", () => {
    draw();
    fireEvent.click(screen.getByRole("button", { name: "Thu gọn menu" }));
    expect(document.cookie).toContain(`${WORK_NAV_COOKIE}=1`);
    expect(screen.getByRole("link", { name: /Hoàn tiền/ })).toHaveAttribute(
      "title",
      "Hoàn tiền",
    );
    fireEvent.click(screen.getByRole("button", { name: "Mở rộng menu" }));
    expect(document.cookie).toContain(`${WORK_NAV_COOKIE}=0`);
  });

  it("the server draws it folded from the cookie value", () => {
    expect(isWorkNavFolded("1")).toBe(true);
    expect(isWorkNavFolded("0")).toBe(false);
    expect(isWorkNavFolded("yes")).toBe(false);
    expect(isWorkNavFolded(undefined)).toBe(false);
    draw(true);
    expect(
      screen.getByRole("button", { name: "Mở rộng menu" }),
    ).toHaveAttribute("aria-expanded", "false");
  });

  it("a folded link with a count keeps its icon, with the count on its corner", () => {
    draw(true);
    const link = screen.getByRole("link", { name: /Chi trả/ });
    expect(link).toHaveClass("relative", "justify-center");
    expect(link).not.toHaveClass("px-3");
    expect(screen.getByText("99+")).toHaveClass("absolute", "right-0", "top-0");
    expect(link.querySelector("svg")).toHaveClass("shrink-0");
  });

  it("draws the folded footer when folded and the footer when open", () => {
    render(
      <WorkNav
        label="Quản trị"
        title="Agora"
        groups={groups}
        footer={<button type="button">Đăng xuất</button>}
        foldedFooter={<button type="button" aria-label="Thoát" />}
      />,
    );
    expect(screen.queryByRole("button", { name: "Thoát" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Thu gọn menu" }));
    expect(screen.getByRole("button", { name: "Thoát" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).toBeNull();
  });

  it("a count says what it counts", () => {
    const item = {
      href: "/seller/notifications",
      label: "Thông báo",
      icon: "bell" as const,
      count: 3,
      countLabel: "chưa đọc",
    };
    render(
      <WorkNav label="Người bán" title="Agora" groups={[{ items: [item] }]} />,
    );
    expect(screen.getByRole("link")).toHaveAccessibleName(
      "Thông báo 3 chưa đọc",
    );
  });

  it("closes the drawer on a route change and does not reopen on the way back", () => {
    const tree = <WorkNav label="Quản trị" title="Agora" groups={groups} />;
    const { rerender } = render(tree);
    fireEvent.click(screen.getByRole("button", { name: "Mở menu" }));
    path.value = "/admin/refunds";
    rerender(<WorkNav label="Quản trị" title="Agora" groups={groups} />);
    expect(screen.queryByRole("dialog")).toBeNull();
    path.value = "/admin/payouts/7";
    rerender(<WorkNav label="Quản trị" title="Agora" groups={groups} />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it.each([
    [true, undefined, "Mở rộng menu"],
    [false, undefined, "Thu gọn menu"],
    [true, false, "Thu gọn menu"],
  ])(
    "without a stored choice folds below lg (narrow %s, stored %s)",
    (narrow, stored, button) => {
      vi.stubGlobal("matchMedia", (query: string) => ({
        matches: narrow && query === "(max-width: 1023px)",
      }));
      render(
        <WorkNav
          label="Quản trị"
          title="Agora"
          groups={groups}
          defaultFolded={stored}
        />,
      );
      expect(screen.getByRole("button", { name: button })).toBeInTheDocument();
      expect(document.cookie).not.toContain(WORK_NAV_COOKIE);
      vi.unstubAllGlobals();
    },
  );

  it("opens the same groups in a drawer and closes it on a link", async () => {
    draw();
    fireEvent.click(screen.getByRole("button", { name: "Mở menu" }));
    const drawer = screen.getByRole("dialog");
    expect(
      within(drawer).getByRole("list", { name: "Tiền" }),
    ).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(within(drawer).getByRole("link", { name: "Hoàn tiền" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
