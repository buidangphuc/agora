import { components } from "@fe-platform/tokens";
import Link from "next/link";
import type { ReactNode } from "react";

import { Icon } from "./Icon";

const { pageHeader } = components;

export interface PageHeaderProps {
  app: "work" | "buyer";
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  back?: { href: string; label: string };
}

export function PageHeader({
  app,
  title,
  description,
  actions,
  back,
}: PageHeaderProps) {
  return (
    <header className={pageHeader.root}>
      {back && (
        <Link href={back.href} className={pageHeader.back}>
          <Icon name="chevron-left" size="sm" />
          {back.label}
        </Link>
      )}
      <div className={pageHeader.row}>
        <div className={pageHeader.text}>
          <h1 className={pageHeader.title[app]}>{title}</h1>
          {description && (
            <p className={pageHeader.description}>{description}</p>
          )}
        </div>
        {actions && <div className={pageHeader.actions}>{actions}</div>}
      </div>
    </header>
  );
}
