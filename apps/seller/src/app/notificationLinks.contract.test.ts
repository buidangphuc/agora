import { readdirSync } from "node:fs";
import { relative } from "node:path";
import { expect, it } from "vitest";

import { notificationHref } from "@/features/seller/notificationHref";

const pages = readdirSync(__dirname, { recursive: true, withFileTypes: true })
  .filter((entry) => entry.isFile() && entry.name === "page.tsx")
  .map((entry) => relative(__dirname, entry.parentPath));

function pagesOf(link: string): string[] {
  const path = new URL(link, "http://seller.test").pathname;
  return pages.filter((dir) => {
    const route = dir
      .split("/")
      .filter((part) => part !== "" && !/^\(.*\)$/.test(part))
      .map((part) => (/^\[.*\]$/.test(part) ? "[^/]+" : part))
      .join("/");
    return new RegExp(`^/${route}$`).test(path);
  });
}

it.each([
  ["/seller/orders/O1", "seller/orders/[id]"],
  ["/seller/orders/O1?tab=returns", "seller/orders/[id]"],
  ["/seller/L1/edit", "seller/[id]/edit"],
  ["/seller/notifications", "seller/notifications"],
  ["/seller/wallet", "seller/wallet"],
])("the notification link %s opens the page %s", (link, page) => {
  expect(pagesOf(link)).toEqual([page]);
});

it("opens a link of the shop here and a chat link on the buyer app", () => {
  expect(notificationHref("/seller/orders/O1?tab=returns")).toBe(
    "/seller/orders/O1?tab=returns",
  );
  expect(notificationHref("/chat/T1")).toBe("http://localhost:3000/chat/T1");
  expect(notificationHref("/chatter")).toBe("/chatter");
  expect(notificationHref("")).toBe("#");
});
