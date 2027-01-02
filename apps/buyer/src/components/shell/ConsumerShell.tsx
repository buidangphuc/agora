import NextLink from "next/link";
import type { ReactNode } from "react";

import { MobileMenu } from "@/components/shell/MobileMenu";
import { ACCOUNT_LINKS, GUEST_LINKS } from "@/components/shell/shellLinks";
import { FloatingChatBubble } from "@/components/ui/FloatingChatBubble";
import { logoutAction } from "@/features/auth/actions";
import { CookieSettingsLink } from "@/features/consent/ConsentBanner";
import { SellerChannelLink } from "@/features/handoff/SellerChannelLink";
import { LegalReacceptance } from "@/features/legal/LegalReacceptance";
import { OPERATOR_FIELDS } from "@/features/legal/operator";
import { SearchBar } from "@/features/search/SearchBar";
import { getCart } from "@/lib/gateway/cart";
import { getPrincipal } from "@/lib/gateway/session";
import { SHIPPING_BRAND } from "@fe-platform/contract/views/parcels";
import { Link } from "@fe-platform/ui/adapters/Link";

const TOP_LINK =
  "inline-flex min-h-touch items-center gap-1 transition hover:text-text-inverse";

async function AuthNav() {
  const principal = getPrincipal();
  if (!principal) {
    return (
      <div className="flex flex-wrap items-center gap-x-3 text-sm text-text-inverse">
        {GUEST_LINKS.map((link) => (
          <NextLink
            key={link.href}
            href={link.href}
            className={`${TOP_LINK} font-medium`}
          >
            {link.label}
          </NextLink>
        ))}
      </div>
    );
  }

  return (
    <div className="flex flex-wrap items-center gap-x-3 text-sm text-text-inverse">
      {ACCOUNT_LINKS.map((link) => (
        <NextLink key={link.href} href={link.href} className={TOP_LINK}>
          {link.label}
        </NextLink>
      ))}
      <div className="flex items-center gap-1.5 font-semibold">
        <div className="grid h-5 w-5 place-items-center rounded-full bg-text-inverse/20 text-xs text-text-inverse">
          👤
        </div>
        <span className="max-w-32 truncate">{principal.name}</span>
      </div>
      <form action={logoutAction} className="inline">
        <button
          type="submit"
          className="inline-flex min-h-touch min-w-touch cursor-pointer items-center justify-center text-xs text-text-inverse/70 underline hover:text-text-inverse"
        >
          Đăng xuất
        </button>
      </form>
    </div>
  );
}

/**
 * Consumer chrome: signature header, disclaimer banner, main container, floating
 * chat and the big footer. Mounted by the (shop) group layout and by the root
 * not-found page; checkout (distraction-free) and the API routes do not use it.
 */
export async function ConsumerShell({ children }: { children: ReactNode }) {
  const cart = await getCart().catch(() => ({ totalItems: 0 }));

  return (
    <>
      {/* ── Signature Gradient Header ── */}
      <header className="bg-gradient-to-r from-primary-600 via-primary-500 to-primary-600 text-text-inverse sticky top-0 z-sticky shadow-md">
        {/* 1. Top Utility Navigation Bar */}
        <div className="hidden border-b border-text-inverse/10 text-sm md:block">
          <div className="mx-auto flex max-w-page flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4">
            {/* Left Side Links */}
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-text-inverse/90">
              <SellerChannelLink className={`${TOP_LINK} font-normal`}>
                Kênh Người Bán
              </SellerChannelLink>
              <span className="text-text-inverse/30">|</span>
              <NextLink href="/assistant" className={`${TOP_LINK} font-bold`}>
                <span className="flex items-center gap-1 rounded-full bg-text-inverse/20 px-2 py-0.5">
                  <span>🤖</span>
                  <span>AI Assistant</span>
                </span>
              </NextLink>
            </div>

            {/* Right Side Links */}
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-text-inverse/90">
              <NextLink href="/notifications" className={TOP_LINK}>
                <svg
                  className="w-3.5 h-3.5 fill-current"
                  viewBox="0 0 16 16"
                  role="img"
                  aria-label="Thông báo"
                >
                  <title>Thông báo</title>
                  <path d="M8 16a2 2 0 0 0 2-2H6a2 2 0 0 0 2 2zM14.2 11.2c-.6-.7-1.7-1.5-1.7-4.5 0-2.6-1.8-4.7-4.2-5.1V1a.8.8 0 0 0-1.6 0v.6C4.3 2 2.5 4.1 2.5 6.7c0 3-1.1 3.8-1.7 4.5-.3.4-.4.8-.4 1.1 0 .9.7 1.7 1.6 1.7h12c.9 0 1.6-.8 1.6-1.7 0-.3-.1-.7-.4-1.1z" />
                </svg>
                <span>Thông Báo</span>
              </NextLink>
              <NextLink href="/vouchers" className={TOP_LINK}>
                <svg
                  className="w-3.5 h-3.5 fill-current"
                  viewBox="0 0 24 24"
                  role="img"
                  aria-label="Kho Voucher"
                >
                  <title>Kho Voucher</title>
                  <path d="M20 4H4c-1.11 0-1.99.89-1.99 2L2 18c0 1.11.89 2 2 2h16c1.11 0 2-.89 2-2V6c0-1.11-.89-2-2-2zm0 14H4v-3.5c.83 0 1.5-.67 1.5-1.5s-.67-1.5-1.5-1.5V6h16v3.5c-.83 0-1.5.67-1.5 1.5s.67 1.5 1.5 1.5V18z" />
                </svg>
                <span>Kho Voucher</span>
              </NextLink>
              <span className="text-text-inverse/30">|</span>
              <AuthNav />
            </div>
          </div>
        </div>

        {/* 2. Main Search & Brand Bar */}
        <div className="mx-auto flex max-w-page items-center justify-between gap-x-2 px-4 py-2 md:gap-x-8 md:pt-3.5 md:pb-2.5">
          <MobileMenu userName={getPrincipal()?.name} />

          {/* Logo */}
          <NextLink
            href="/"
            className="hidden shrink-0 items-center gap-2.5 text-text-inverse transition hover:opacity-95 md:flex"
          >
            <div className="relative grid h-10 w-10 place-items-center rounded-xl bg-text-inverse/20 text-xl font-bold text-text-inverse shadow-inner">
              🛍️
            </div>
            <div className="flex flex-col">
              <span className="font-black text-2xl tracking-tight leading-none">
                Agora
              </span>
              <span className="text-xs font-bold tracking-wider text-text-inverse/80 uppercase mt-0.5">
                Sàn thương mại điện tử
              </span>
            </div>
          </NextLink>

          {/* Search Bar with pills */}
          <div className="min-w-0 max-w-3xl flex-1">
            <div className="w-full">
              <SearchBar />
            </div>
          </div>

          {/* Cart Icon with Live Counter */}
          <NextLink
            href="/cart"
            className="relative flex min-h-touch min-w-touch shrink-0 items-center justify-center text-text-inverse transition hover:opacity-90"
          >
            <svg
              className="w-7 h-7 fill-white"
              viewBox="0 0 24 24"
              role="img"
              aria-label="Giỏ hàng"
            >
              <title>Giỏ hàng</title>
              <path d="M10 19.5c0 .829-.672 1.5-1.5 1.5s-1.5-.671-1.5-1.5c0-.828.672-1.5 1.5-1.5s1.5.672 1.5 1.5zm3.5-1.5c-.828 0-1.5.671-1.5 1.5s.672 1.5 1.5 1.5 1.5-.671 1.5-1.5c0-.828-.672-1.5-1.5-1.5zm1.33-2l.9-5h-10.33l-.4-2h-2v2h1.24l1.6 8h10.45l-.46-3zm-1.83-6l-.54 3h-8.06l-.6-3h9.2z" />
            </svg>
            {cart.totalItems > 0 && (
              <span className="absolute -top-1 right-0 grid h-5 min-w-5 place-items-center rounded-full bg-surface-card px-1 text-xs font-black text-action-primary shadow-md">
                {cart.totalItems}
              </span>
            )}
          </NextLink>
        </div>
      </header>

      {/* ── Architectural & Educational Disclaimer Banner ── */}
      <div className="bg-surface-warning border-b border-border-warning-subtle text-text-primary text-xs py-2.5 px-4 shadow-xs">
        <div className="mx-auto max-w-page flex flex-col sm:flex-row sm:items-center justify-between gap-2">
          <div className="flex items-start sm:items-center gap-2.5">
            <span className="text-base leading-none">💡</span>
            <span className="text-xs text-text-secondary leading-relaxed">
              <strong className="text-text-warning font-bold">
                Tuyên bố đồ án & nghiên cứu kiến trúc:
              </strong>{" "}
              Toàn bộ giao diện và các luồng trải nghiệm này được xây dựng hoàn
              toàn vì mục đích{" "}
              <em>
                học tập, nghiên cứu kiến trúc Microservices gRPC, Event-Driven
                Kafka, CQRS & Saga Pattern
              </em>{" "}
              (tham khảo từ các mô hình TMĐT phổ biến),{" "}
              <strong>
                phi thương mại và hoàn toàn không có ý định sao chép/clone
                thương hiệu
              </strong>
              .
            </span>
          </div>
          <span className="inline-block self-start sm:self-auto text-xs bg-surface-warning border border-border-warning-subtle text-text-warning font-bold px-2 py-0.5 rounded uppercase tracking-wider shrink-0">
            Agora
          </span>
        </div>
      </div>

      {/* ── Main Content Area ── */}
      <main className="mx-auto max-w-page px-4 py-5 flex-1 w-full">
        {children}
      </main>

      <LegalReacceptance />

      {/* Floating Chat Bubble */}
      <FloatingChatBubble />

      {/* ── Footer ── */}
      <footer
        data-testid="shell-footer"
        className="mt-16 border-t-4 border-action-primary bg-surface-card text-text-secondary text-xs"
      >
        <div className="mx-auto max-w-page px-4 py-10 grid grid-cols-2 md:grid-cols-5 gap-8">
          <div>
            <h4 className="font-bold text-text-primary uppercase mb-3 text-xs tracking-wider">
              CHĂM SÓC KHÁCH HÀNG
            </h4>
            <ul className="text-xs text-text-secondary [&_a]:inline-flex [&_a]:min-h-touch [&_a]:items-center">
              <li>
                <Link href="/account/orders" variant="subtle">
                  Tra Cứu Đơn Hàng & Vận Đơn
                </Link>
              </li>
              <li>
                <Link href="/chinh-sach-doi-tra" variant="subtle">
                  Chính Sách Trả Hàng & Hoàn Tiền (RMA)
                </Link>
              </li>
            </ul>
          </div>

          <div>
            <h4 className="font-bold text-text-primary uppercase mb-3 text-xs tracking-wider">
              VỀ MARKETPLACE
            </h4>
            <ul className="text-xs text-text-secondary [&_a]:inline-flex [&_a]:min-h-touch [&_a]:items-center">
              <li>
                <Link href="/" variant="subtle">
                  Giới Thiệu Đồ Án
                </Link>
              </li>
              <li>
                <SellerChannelLink className="text-text-secondary transition hover:text-text-primary">
                  Kênh Người Bán & Quản Lý Kho
                </SellerChannelLink>
              </li>
              <li>
                <Link href="/vouchers" variant="subtle">
                  Kho Voucher Khuyến Mãi
                </Link>
              </li>
              <li>
                <Link href="/dieu-khoan-su-dung" variant="subtle">
                  Điều Khoản Sử Dụng
                </Link>
              </li>
              <li>
                <Link href="/chinh-sach-bao-mat" variant="subtle">
                  Chính Sách Bảo Mật
                </Link>
              </li>
              <li>
                <Link href="/quy-che-hoat-dong" variant="subtle">
                  Quy Chế Hoạt Động
                </Link>
              </li>
              <li>
                <Link href="/hang-cam-kinh-doanh" variant="subtle">
                  Hàng Cấm Kinh Doanh
                </Link>
              </li>
              <li>
                <Link href="/giai-quyet-khieu-nai" variant="subtle">
                  Giải Quyết Khiếu Nại
                </Link>
              </li>
              <li>
                <Link href="/dieu-khoan-nguoi-ban" variant="subtle">
                  Điều Khoản Người Bán
                </Link>
              </li>
            </ul>
          </div>

          <div>
            <h4 className="font-bold text-text-primary uppercase mb-3 text-xs tracking-wider">
              THANH TOÁN
            </h4>
            <div className="grid grid-cols-2 gap-2 text-text-secondary text-xs font-medium">
              <span className="p-1.5 border border-border-subtle rounded bg-surface-card text-center shadow-2xs font-bold">
                Mã QR
              </span>
              <span className="p-1.5 border border-border-subtle rounded bg-surface-card text-center shadow-2xs">
                Thẻ
              </span>
              <span className="p-1.5 border border-border-subtle rounded bg-surface-card text-center shadow-2xs">
                Ví điện tử
              </span>
              <span className="p-1.5 border border-border-subtle rounded bg-surface-card text-center shadow-2xs">
                COD
              </span>
            </div>
          </div>

          <div>
            <h4 className="font-bold text-text-primary uppercase mb-3 text-xs tracking-wider">
              ĐƠN VỊ VẬN CHUYỂN
            </h4>
            <div className="grid grid-cols-2 gap-2 text-text-secondary text-xs font-medium">
              <span className="p-1.5 border border-border-subtle rounded bg-surface-card text-center font-bold text-action-primary shadow-2xs">
                {SHIPPING_BRAND.vi}
              </span>
            </div>
          </div>

          <div>
            <h4 className="font-bold text-text-primary uppercase mb-3 text-xs tracking-wider">
              KIẾN TRÚC HỆ THỐNG
            </h4>
            <div className="space-y-1.5 text-text-secondary text-xs">
              <p className="font-bold text-text-primary">Microservices</p>
              <p>• Next.js 14 App Router SSR</p>
              <p>• Envoy / Connect Edge Gateway</p>
              <p>• 8 Go gRPC Services</p>
              <p>• Kafka CQRS & OpenSearch</p>
            </div>
          </div>
        </div>

        <div className="border-t bg-surface-page py-6 text-center text-text-secondary text-xs space-y-1">
          <ul data-testid="operator-info">
            {OPERATOR_FIELDS.map((f) => (
              <li key={f.label}>
                {f.label}: {f.value}
              </li>
            ))}
          </ul>
          <p>
            © 2026 Agora. Xây dựng phục vụ mục đích học tập & nghiên cứu kiến
            trúc hệ thống.
          </p>
          <p className="[&_button]:min-h-touch">
            <CookieSettingsLink />
          </p>
        </div>
      </footer>
    </>
  );
}
