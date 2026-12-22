"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { buyerAppUrl } from "@/lib/apps";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Result } from "@fe-platform/ui/adapters/Result";

import { SellerAccessDenied } from "./SellerAccessDenied";
import { SellerLogoutButton } from "./SellerLogoutButton";
import { SELLER_TERMS_VERSION } from "./domain/onboardingTerms";
import { acceptSellerTerms } from "./onboarding";

export function SellerOnboarding() {
  const [error, setError] = useState("");
  const [denied, setDenied] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();

  if (denied) return <SellerAccessDenied restricted />;

  async function accept() {
    setError("");
    const ran = await run(() => acceptSellerTerms(SELLER_TERMS_VERSION));
    if (!ran.ok) return;
    const res = ran.value;
    if (!res) return;
    if (res.error === "denied") setDenied(true);
    else setError(res.error);
  }

  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-10">
      <Result
        status="info"
        title="Trở thành Người Bán"
        subTitle={`Điều khoản Người Bán, phiên bản ${SELLER_TERMS_VERSION}`}
        extra={
          <div className="space-y-3">
            <p>
              Bằng việc tiếp tục, bạn đồng ý với điều khoản dành cho Người Bán
              và bắt đầu đăng bán sản phẩm trên nền tảng.
            </p>
            <p>
              <a
                href={buyerAppUrl("/dieu-khoan-nguoi-ban")}
                target="_blank"
                rel="noopener noreferrer"
                className="text-sm underline"
              >
                Xem điều khoản Người Bán
              </a>
            </p>
            {error && <Alert type="error" description={error} />}
            <Button onClick={accept} disabled={pending} isLoading={pending}>
              Đồng ý và trở thành Người Bán
            </Button>
            <div className="flex flex-wrap justify-center gap-3">
              <a
                href={buyerAppUrl("/")}
                className="text-sm text-text-secondary hover:text-text-primary"
              >
                Về trang mua sắm
              </a>
            </div>
            <SellerLogoutButton />
          </div>
        }
      />
    </main>
  );
}
