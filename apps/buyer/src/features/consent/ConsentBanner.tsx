"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useEffect, useState } from "react";

import {
  type ConsentGroups,
  readConsent,
  writeConsent,
} from "@fe-platform/analytics/consent";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { recordBannerConsent } from "./actions";

const OPEN_EVENT = "agora:consent:open";
const CHANGE_EVENT = "agora:consent:change";

const GROUPS: { key: keyof ConsentGroups; label: string; hint: string }[] = [
  {
    key: "analytics",
    label: labelOf("consentPurpose", "ANALYTICS"),
    hint: "Giúp chúng tôi hiểu cách trang web được sử dụng.",
  },
  {
    key: "marketing",
    label: labelOf("consentPurpose", "MARKETING"),
    hint: "Giúp chúng tôi đo lường và cải thiện quảng cáo.",
  },
  {
    key: "personalization",
    label: labelOf("consentPurpose", "PERSONALIZATION"),
    hint: "Điều chỉnh gợi ý theo hoạt động của bạn.",
  },
];

const NONE: ConsentGroups = {
  analytics: false,
  marketing: false,
  personalization: false,
};

export function ConsentBanner() {
  const [open, setOpen] = useState(false);
  const [choice, setChoice] = useState<ConsentGroups>(NONE);
  const [detail, setDetail] = useState(false);

  useEffect(() => {
    const current = readConsent();
    if (current.version === 0) setOpen(true);
    const reopen = () => {
      const c = readConsent();
      setChoice(
        c.version === 0
          ? NONE
          : {
              analytics: c.analytics,
              marketing: c.marketing,
              personalization: c.personalization,
            },
      );
      setDetail(true);
      setOpen(true);
    };
    window.addEventListener(OPEN_EVENT, reopen);
    return () => window.removeEventListener(OPEN_EVENT, reopen);
  }, []);

  if (!open) return null;

  const commit = (groups: ConsentGroups) => {
    const prev = readConsent();
    writeConsent(groups);
    recordBannerConsent(prev, groups).catch(() => {});
    window.dispatchEvent(new CustomEvent(CHANGE_EVENT, { detail: groups }));
    setDetail(false);
    setOpen(false);
  };

  return (
    <div
      className="fixed inset-x-0 z-notice p-2"
      style={{ bottom: "var(--bottom-bar-height, 0px)" }}
    >
      <dialog
        open
        aria-labelledby="consent-title"
        className="static mx-auto max-h-96 w-full max-w-2xl overflow-y-auto rounded-lg border border-border-subtle bg-surface-card p-3 text-sm text-text-secondary shadow-xl"
      >
        <h2 id="consent-title" className="font-bold text-text-primary">
          Tùy chọn cookie
        </h2>
        <p>
          Cookie phân tích và quảng cáo chỉ bật khi bạn đồng ý.{" "}
          <Link href="/chinh-sach-bao-mat">Chính sách bảo mật</Link>
        </p>
        {detail && (
          <div className="mt-2 space-y-2">
            {GROUPS.map((g) => (
              <label key={g.key} className="flex min-h-touch items-start gap-2">
                <input
                  type="checkbox"
                  checked={choice[g.key]}
                  onChange={(e) =>
                    setChoice((prev) => ({
                      ...prev,
                      [g.key]: e.target.checked,
                    }))
                  }
                  aria-label={g.label}
                  className="mt-1"
                />
                <span>
                  <span className="font-medium">{g.label}</span>
                  <span className="block text-xs text-text-secondary">
                    {g.hint}
                  </span>
                </span>
              </label>
            ))}
          </div>
        )}
        <div className="mt-2 grid grid-cols-2 gap-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => commit(NONE)}
          >
            Từ chối tất cả
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() =>
              commit({
                analytics: true,
                marketing: true,
                personalization: true,
              })
            }
          >
            Chấp nhận tất cả
          </Button>
          <div className="col-span-2 flex justify-center">
            {detail ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => commit(choice)}
              >
                Lưu lựa chọn
              </Button>
            ) : (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setDetail(true)}
              >
                Tùy chỉnh
              </Button>
            )}
          </div>
        </div>
      </dialog>
    </div>
  );
}

export function CookieSettingsLink() {
  return (
    <button
      type="button"
      className="underline hover:text-text-primary"
      onClick={() => window.dispatchEvent(new CustomEvent(OPEN_EVENT))}
    >
      Cài đặt cookie
    </button>
  );
}
