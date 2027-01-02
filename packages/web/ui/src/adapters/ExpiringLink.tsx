"use client";

import { useRouter } from "next/navigation";
import {
  type AnchorHTMLAttributes,
  type ReactNode,
  useEffect,
  useState,
} from "react";

import { Button } from "./Button";

function lifetimeOf(href: string): number | undefined {
  const seconds = /[?&]X-Amz-Expires=(\d+)/.exec(href)?.[1];
  return seconds ? Number(seconds) * 1000 : undefined;
}

function Ended() {
  const router = useRouter();
  return (
    <Button size="sm" variant="outline" onClick={() => router.refresh()}>
      Ảnh đã hết hạn xem. Tải lại
    </Button>
  );
}

type ExpiringLinkProps = AnchorHTMLAttributes<HTMLAnchorElement> & {
  href: string;
  children: ReactNode;
};

/** A link to a signed object in a new tab. When the signature ends, or the store no longer answers, the link and its picture are replaced by a button that reads the page again. A link without a signature stays. */
export function ExpiringLink({ href, children, ...rest }: ExpiringLinkProps) {
  const lifetime = lifetimeOf(href);
  const [ended, setEnded] = useState("");

  useEffect(() => {
    if (lifetime === undefined) return;
    const timer = setTimeout(() => setEnded(href), lifetime);
    return () => clearTimeout(timer);
  }, [href, lifetime]);

  if (ended === href) return <Ended />;
  return (
    <a
      target="_blank"
      rel="noopener noreferrer"
      {...rest}
      href={href}
      onErrorCapture={lifetime === undefined ? undefined : () => setEnded(href)}
    >
      {children}
    </a>
  );
}
