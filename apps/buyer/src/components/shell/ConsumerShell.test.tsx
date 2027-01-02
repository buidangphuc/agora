import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";
import { render, screen, within } from "@testing-library/react";
import {
  Children,
  type ReactElement,
  type ReactNode,
  isValidElement,
} from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { BottomBar } from "@fe-platform/ui/adapters/BottomBar";
import { ConsumerShell } from "./ConsumerShell";
import { ACCOUNT_LINKS } from "./shellLinks";

vi.mock("@/lib/gateway/cart", () => ({
  getCart: async () => ({ totalItems: 0 }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({ id: "u1", name: "Buyer", scopes: [] }),
}));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

function findElement(
  node: ReactNode,
  match: (el: ReactElement) => boolean,
): ReactElement | undefined {
  for (const child of Children.toArray(node)) {
    if (!isValidElement(child)) continue;
    if (match(child)) return child;
    const found = findElement(
      (child.props as { children?: ReactNode }).children,
      match,
    );
    if (found) return found;
  }
  return undefined;
}

// ConsumerShell is an async server component with an async child (AuthNav), which jsdom cannot
// render, and jsdom has no layout; assert where the buy-bar space is reserved instead.
describe("buy-bar space", () => {
  const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");
  const css = readFileSync(
    createRequire(__filename).resolve("@fe-platform/config/shop.css"),
    "utf8",
  );

  it("is reserved on body below lg, not inside the footer", () => {
    expect(css).toMatch(
      /body\s*\{\s*padding-bottom: var\(--bottom-bar-height, 0px\);/,
    );
    const footer = shell.slice(
      shell.indexOf("<footer"),
      shell.indexOf(">", shell.indexOf("<footer")),
    );
    expect(footer).not.toContain("buy-bar");
  });
});

describe("cart bar with a notice", () => {
  const css = readFileSync(
    createRequire(__filename).resolve("@fe-platform/config/shop.css"),
    "utf8",
  );

  it("keeps the end of the page clear of the taller bar below lg", () => {
    expect(css).toMatch(
      /body\s*\{\s*padding-bottom: var\(--bottom-bar-height, 0px\);/,
    );
    expect(css).not.toContain("mobile-summary-notice");
  });
});

describe("room for the bottom bar before its height is measured", () => {
  const css = readFileSync(
    createRequire(__filename).resolve("@fe-platform/config/shop.css"),
    "utf8",
  );

  it("is held below lg by the style sheet alone, on a page with a bar", () => {
    expect(css).toMatch(
      /@media \(max-width: 1023px\)\s*\{\s*:root:has\(\[data-bottom-bar\]\)\s*\{\s*--bottom-bar-height: 8rem;/,
    );
    const markup = renderToStaticMarkup(<BottomBar action={null} />);
    expect(markup).toContain("data-bottom-bar");
  });
});

describe("seller channel links", () => {
  const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");

  it("[Buyer to seller signed in] go through SellerChannelLink, never a bare seller URL or href", () => {
    expect(shell.match(/<SellerChannelLink/g)).toHaveLength(2);
    expect(shell).not.toContain("sellerEntryUrl(");
    expect(shell).not.toContain("sellerAppUrl(");
  });
});

describe("footer legal links", () => {
  const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");
  const footer = shell.slice(shell.indexOf("<footer"));
  const slugs = [
    "dieu-khoan-su-dung",
    "chinh-sach-bao-mat",
    "quy-che-hoat-dong",
    "chinh-sach-doi-tra",
    "hang-cam-kinh-doanh",
    "giai-quyet-khieu-nai",
    "dieu-khoan-nguoi-ban",
  ];

  it.each(slugs)("[Footer exposes the legal links] links /%s", (slug) => {
    expect(footer).toContain(`href="/${slug}"`);
  });

  it("[Footer exposes the legal links] RMA entry targets /chinh-sach-doi-tra, not /account/orders", () => {
    const m = footer.match(
      /<Link\s+href="([^"]+)"[^>]*>\s*Chính Sách Trả Hàng & Hoàn Tiền \(RMA\)/,
    );
    expect(m?.[1]).toBe("/chinh-sach-doi-tra");
  });

  it("[Footer shows the operator placeholders] renders the operator fields from operator.ts", () => {
    expect(shell).toMatch(/features\/legal\/operator/);
    expect(footer).toContain("OPERATOR_FIELDS");
  });

  it("[Footer never links legal pages that are missing] every footer legal href has a content file", () => {
    const hrefs = [...footer.matchAll(/href="\/([a-z-]+)"/g)].map((m) => m[1]);
    const legal = hrefs.filter((h) => slugs.includes(h));
    expect(new Set(legal).size).toBe(7);
    for (const h of new Set(legal)) {
      expect(
        existsSync(join(__dirname, "../../../content/legal", `${h}.md`)),
      ).toBe(true);
    }
  });
});

describe("legal re-acceptance mount", () => {
  const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");

  it("[A legacy user is prompted and accepts] the shell imports and mounts LegalReacceptance", () => {
    expect(shell).toMatch(/features\/legal\/LegalReacceptance/);
    expect(shell).toMatch(/<LegalReacceptance\b/);
  });
});

describe("account links", () => {
  const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");

  it("PV1 the signed-in account links include /account/privacy", () => {
    expect(shell).toContain("ACCOUNT_LINKS");
    expect(ACCOUNT_LINKS.map((l) => l.href)).toContain("/account/privacy");
  });
});

describe("buyer verification link", () => {
  it("[Buyer navigation has no verification link] the top bar has no link to /account/verification", () => {
    const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");
    expect(shell).not.toContain("/account/verification");
  });
});

describe("rendered shell", () => {
  it("the signed-in nav links Bảo Mật to /account/security", async () => {
    const tree = await ConsumerShell({ children: null });
    const authNav = findElement(
      tree,
      (el) => typeof el.type === "function" && el.type.name === "AuthNav",
    );
    const AuthNav = authNav?.type as () => Promise<ReactElement>;
    render(await AuthNav());
    expect(screen.getByRole("link", { name: "Bảo Mật" })).toHaveAttribute(
      "href",
      "/account/security",
    );
  });

  it("the footer shows the four labelled operator fields with the placeholder", async () => {
    const tree = await ConsumerShell({ children: null });
    const footer = findElement(tree, (el) => el.type === "footer");
    render(footer as ReactElement);
    const items = within(screen.getByTestId("operator-info")).getAllByRole(
      "listitem",
    );
    expect(items.map((li) => li.textContent)).toEqual(
      [
        "Tên đơn vị vận hành",
        "Mã số doanh nghiệp",
        "Địa chỉ",
        "Đăng ký với Bộ Công Thương",
      ].map((label) => `${label}: [DO BỘ PHẬN PHÁP CHẾ CUNG CẤP]`),
    );
  });
});

describe("phone header", () => {
  const shell = readFileSync(join(__dirname, "ConsumerShell.tsx"), "utf8");
  const header = shell.slice(
    shell.indexOf("<header"),
    shell.indexOf("</header>"),
  );

  it("is one row below lg: the utility row gives way to the menu, and the logo shows from md", () => {
    expect(header).toMatch(/hidden [^"]*lg:block/);
    expect(header).not.toContain("md:block");
    expect(header).toMatch(/<MobileMenu\b/);
    expect(header).toMatch(/hidden [^"]*md:flex[^"]*"\s*>\s*<div[^>]*>\s*🛍️/);
    expect(header).not.toContain("order-last");
    expect(header).toContain("z-sticky");
  });

  it("has no control that does nothing and no link that leads elsewhere than its label", () => {
    for (const dead of [
      "Hỗ Trợ",
      "Tiếng Việt",
      "Kết nối",
      "facebook.com",
      "instagram.com",
      "Trung Tâm Trợ Giúp",
      "Hướng Dẫn Mua Hàng",
      "Chăm Sóc Khách Hàng 24/7",
      "cursor-pointer hidden",
    ]) {
      expect(shell).not.toContain(dead);
    }
  });

  it("keeps the utility row on one line at lg: two links are icons below xl", () => {
    expect(header).toContain("lg:block");
    expect(header).not.toContain("flex-wrap");
    for (const label of ["Thông Báo", "Kho Voucher"]) {
      expect(header).toContain(
        `<span className="hidden xl:inline">${label}</span>`,
      );
    }
    expect(shell).toContain("max-w-24 truncate xl:max-w-32");
  });

  it("gives every header and footer control 44 px", () => {
    expect(shell).toMatch(/const TOP_LINK =\s*"[^"]*min-h-touch/);
    expect(header.match(/TOP_LINK/g)?.length).toBeGreaterThanOrEqual(4);
    expect(header).toContain("min-h-touch min-w-touch");
    const footer = shell.slice(shell.indexOf("<footer"));
    expect(footer).toContain("[&_a]:min-h-touch");
    expect(footer).toContain("[&_button]:min-h-touch");
  });
});
