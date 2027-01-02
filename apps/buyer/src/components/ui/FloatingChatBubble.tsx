"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

export function FloatingChatBubble() {
  const pathname = usePathname();

  // Don't show floating chat bubble if already inside /chat to avoid clutter
  if (pathname.startsWith("/chat")) {
    return null;
  }

  return (
    <div className="fixed bottom-5 right-5 z-40 md:bottom-6 md:right-6 [body:has([data-testid=buy-bar])_&]:bottom-24 lg:[body:has([data-testid=buy-bar])_&]:bottom-6 [body:has([data-testid=mobile-summary-bar])_&]:hidden lg:[body:has([data-testid=mobile-summary-bar])_&]:block select-none group">
      <Link
        href="/chat"
        aria-label="Mở hộp thư tin nhắn và hỗ trợ"
        className="flex items-center gap-2 rounded-full bg-gradient-to-r from-primary-600 to-primary-600 px-4 py-3 text-text-inverse shadow-lg shadow-primary-500/30 hover:shadow-primary-500/50 hover:scale-105 active:scale-95 transition-all duration-200"
      >
        <span className="text-xl leading-none">💬</span>

        <span className="text-xs font-bold tracking-wide hidden sm:inline-block">
          Chat
        </span>

        {/* Floating tooltip on hover for desktop */}
        <span className="pointer-events-none absolute right-0 bottom-full mb-2 hidden md:group-hover:flex items-center whitespace-nowrap rounded-lg bg-neutral-900 px-3 py-1.5 text-xs font-medium text-text-inverse shadow-md opacity-0 group-hover:opacity-100 transition-opacity">
          Nhắn tin với Người bán & Hỗ trợ
          <span className="absolute top-full right-6 -mt-1 border-4 border-transparent border-t-neutral-900" />
        </span>
      </Link>
    </div>
  );
}
