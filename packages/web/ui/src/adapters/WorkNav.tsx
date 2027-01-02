"use client";

import { components } from "@fe-platform/tokens";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { type ReactNode, useEffect, useId, useState } from "react";

import { Drawer } from "./Drawer";
import { Icon, type IconName } from "./Icon";
import { WORK_NAV_COOKIE, currentHref } from "./workNavState";

const { workNav } = components;

export interface WorkNavItem {
  href: string;
  label: string;
  icon: IconName;
  count?: number;
  countLabel?: string;
}

export interface WorkNavGroup {
  name?: string;
  items: WorkNavItem[];
}

export interface WorkNavProps {
  label: string;
  title: string;
  groups: WorkNavGroup[];
  defaultFolded?: boolean;
  footer?: ReactNode;
  foldedFooter?: ReactNode;
  pathname?: string;
}

function Groups({
  label,
  groups,
  current,
  folded = false,
  onNavigate,
}: {
  label: string;
  groups: WorkNavGroup[];
  current: string | undefined;
  folded?: boolean;
  onNavigate?: () => void;
}) {
  const id = useId();
  return (
    <nav aria-label={label} className={workNav.nav}>
      {groups.map((group, index) => (
        <div key={group.name ?? group.items[0]?.href}>
          {group.name && (
            <p
              id={`${id}-${index}`}
              className={folded ? workNav.hidden : workNav.groupName}
            >
              {group.name}
            </p>
          )}
          <ul
            aria-labelledby={group.name ? `${id}-${index}` : undefined}
            className={workNav.list}
          >
            {group.items.map((item) => (
              <li key={item.href}>
                <Link
                  href={item.href}
                  title={folded ? item.label : undefined}
                  aria-current={item.href === current ? "page" : undefined}
                  onClick={onNavigate}
                  className={`${workNav.item} ${item.href === current ? workNav.active : workNav.inactive} ${folded ? workNav.itemFolded : workNav.itemOpen}`}
                >
                  <Icon name={item.icon} />
                  <span className={folded ? workNav.hidden : workNav.label}>
                    {item.label}
                  </span>
                  {item.count ? (
                    <>
                      {" "}
                      <span
                        className={`${workNav.count} ${folded ? workNav.countFolded : workNav.countOpen}`}
                      >
                        {item.count > 99 ? "99+" : item.count}
                      </span>
                      {item.countLabel && (
                        <span className={workNav.hidden}>
                          {" "}
                          {item.countLabel}
                        </span>
                      )}
                    </>
                  ) : null}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  );
}

export function WorkNav({
  label,
  title,
  groups,
  defaultFolded,
  footer,
  foldedFooter,
  pathname,
}: WorkNavProps) {
  const routerPath = usePathname() ?? "";
  const [folded, setFolded] = useState(defaultFolded ?? false);
  const [openedOn, setOpenedOn] = useState<string | null>(null);
  if (openedOn !== null && openedOn !== routerPath) setOpenedOn(null);
  const open = openedOn === routerPath;
  useEffect(() => {
    if (
      defaultFolded === undefined &&
      window.matchMedia?.("(max-width: 1023px)").matches
    ) {
      setFolded(true);
    }
  }, [defaultFolded]);
  const sideFooter = folded ? foldedFooter : footer;
  const current = currentHref(
    groups.flatMap((group) => group.items.map((item) => item.href)),
    pathname ?? routerPath,
  );
  const toggle = () => {
    document.cookie = `${WORK_NAV_COOKIE}=${folded ? "0" : "1"}; path=/; max-age=31536000; samesite=lax`;
    setFolded(!folded);
  };
  return (
    <>
      <div className={workNav.phoneBar}>
        <button
          type="button"
          aria-label="Mở menu"
          aria-expanded={open}
          onClick={() => setOpenedOn(routerPath)}
          className={workNav.button}
        >
          <Icon name="menu" />
        </button>
        <span className={workNav.title}>{title}</span>
      </div>
      <Drawer
        isOpen={open}
        onClose={() => setOpenedOn(null)}
        title={title}
        placement="left"
        size="sm"
        footer={footer}
      >
        <Groups
          label={label}
          groups={groups}
          current={current}
          onNavigate={() => setOpenedOn(null)}
        />
      </Drawer>
      <aside
        className={`${workNav.side} ${folded ? workNav.narrow : workNav.wide}`}
      >
        <div className={workNav.head}>
          <span className={folded ? workNav.hidden : workNav.title}>
            {title}
          </span>
          <button
            type="button"
            aria-label={folded ? "Mở rộng menu" : "Thu gọn menu"}
            aria-expanded={!folded}
            onClick={toggle}
            className={workNav.button}
          >
            <Icon name={folded ? "panel-open" : "panel-close"} />
          </button>
        </div>
        <Groups
          label={label}
          groups={groups}
          current={current}
          folded={folded}
        />
        {sideFooter && <div className={workNav.footer}>{sideFooter}</div>}
      </aside>
    </>
  );
}
