import "./globals.css";

import type { Metadata } from "next";
import type { ReactNode } from "react";

import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";

export const metadata: Metadata = {
  title: { default: "Quản trị sàn | Agora", template: "%s | Agora" },
  robots: { index: false, follow: false },
  referrer: "no-referrer",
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
