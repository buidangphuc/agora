import "@fe-platform/config/shop.css";

import type { Metadata } from "next";
import type { ReactNode } from "react";

import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";

export const metadata: Metadata = {
  title: { default: "Kênh Người Bán | Agora", template: "%s | Agora" },
  description: "Quản lý sản phẩm, đơn hàng và gian hàng của người bán.",
  robots: { index: false, follow: false },
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="vi">
      <body className="bg-surface-page text-text-primary flex flex-col min-h-screen font-sans antialiased">
        <ToastProvider>{children}</ToastProvider>
      </body>
    </html>
  );
}
