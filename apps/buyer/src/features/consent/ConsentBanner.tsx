"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { unstable_rethrow } from "next/navigation";
import { useEffect, useRef, useState } from "react";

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
  const firstGroup = useRef<HTMLInputElement>(null);
  const focusGroups = useRef(false);

  useEffect(() => {
    if (detail && focusGroups.current) firstGroup.current?.focus();
    focusGroups.current = false;
  }, [detail]);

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
    recordBannerConsent(prev, groups).catch((thrown: unknown) => {
      unstable_rethrow(thrown);
    });
    window.dispatchEvent(new CustomEvent(CHANGE_EVENT, { detail: groups }));
    setDetail(false);
    setOpen(false);
  };

  return (
    <div className="bottom-bar-offset fixed inset-x-0 z-notice p-2">
      <dialog
        open
        aria-labelledby="consent-title"
        className="static mx-auto flex w-full max-w-2xl flex-col lg:ml-0 lg:max-w-lg rounded-lg border border-border-subtle bg-surface-card p-3 text-sm text-text-secondary shadow-xl"
        style={{
          maxHeight:
            "min(24rem, calc(100dvh - var(--bottom-bar-height, 0px) - 1rem))",
        }}
      >
        <div className="min-h-0 overflow-y-auto">
          <h2 id="consent-title" className="font-bold text-text-primary">
            Tùy chọn cookie
          </h2>
          <p>
            Cookie phân tích, tiếp thị và cá nhân hóa chỉ bật khi bạn đồng ý.{" "}
            <Link href="/chinh-sach-bao-mat">Chính sách bảo mật</Link>
          </p>
          <div id="consent-groups" hidden={!detail}>
            {detail && (
              <div className="mt-2 space-y-2">
                {GROUPS.map((g, i) => (
                  <label
                    key={g.key}
                    className="flex min-h-touch items-start gap-2"
                  >
                    <input
                      ref={i === 0 ? firstGroup : undefined}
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
                <div className="flex justify-center">
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => commit(choice)}
                  >
                    Lưu lựa chọn
                  </Button>
                </div>
              </div>
            )}
          </div>
        </div>
        <div className="mt-2 grid shrink-0 grid-cols-2 gap-2">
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
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-expanded={detail}
              aria-controls="consent-groups"
              onClick={() => {
                focusGroups.current = !detail;
                setDetail(!detail);
              }}
            >
              Tùy chỉnh
            </Button>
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
