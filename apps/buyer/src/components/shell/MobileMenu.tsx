"use client";

import { BoxLink as NextLink } from "@fe-platform/ui/adapters/BoxLink";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

import { logoutAction } from "@/features/auth/actions";
import { SellerChannelLink } from "@/features/handoff/SellerChannelLink";
import { Drawer } from "@fe-platform/ui/adapters/Drawer";
import { Icon } from "@fe-platform/ui/adapters/Icon";

import { ACCOUNT_LINKS, GUEST_LINKS } from "./shellLinks";

const ITEM =
  "flex min-h-touch w-full items-center rounded-lg px-3 text-sm font-medium text-text-primary hover:bg-surface-muted focus-visible:ring-2 focus-visible:ring-focus-ring";

const SHOP_LINKS = [
  { href: "/", label: "Trang chủ" },
  { href: "/assistant", label: "AI Assistant" },
  { href: "/notifications", label: "Thông Báo" },
  { href: "/vouchers", label: "Kho Voucher" },
];

export function MobileMenu({ userName }: { userName?: string }) {
  const [open, setOpen] = useState(false);
  const pathname = usePathname();
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new page or another user closes the menu
  useEffect(() => setOpen(false), [pathname, userName]);

  return (
    <>
      <button
        type="button"
        aria-label="Mở menu"
        aria-expanded={open}
        onClick={() => setOpen(true)}
        className="inline-flex min-h-touch min-w-touch shrink-0 items-center justify-center rounded-lg text-text-inverse focus-visible:ring-2 focus-visible:ring-focus-ring lg:hidden"
      >
        <Icon name="menu" size="lg" />
      </button>
      <Drawer
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Menu"
        placement="left"
        size="sm"
      >
        {/* biome-ignore lint/a11y/useKeyWithClickEvents: links fire click from the keyboard */}
        <nav
          aria-label="Menu chính"
          className="space-y-1"
          onClick={(e) => {
            if ((e.target as HTMLElement).closest("a")) setOpen(false);
          }}
        >
          {userName && (
            <p className="truncate px-3 py-2 font-semibold text-text-primary">
              {userName}
            </p>
          )}
          {[...(userName ? ACCOUNT_LINKS : GUEST_LINKS), ...SHOP_LINKS].map(
            (link) => (
              <NextLink key={link.href} href={link.href} className={ITEM}>
                {link.label}
              </NextLink>
            ),
          )}
          <SellerChannelLink className={ITEM}>Kênh Người Bán</SellerChannelLink>
          {userName && (
            <form action={logoutAction}>
              <button type="submit" className={ITEM}>
                Đăng xuất
              </button>
            </form>
          )}
        </nav>
      </Drawer>
    </>
  );
}
