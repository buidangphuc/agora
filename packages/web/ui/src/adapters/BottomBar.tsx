"use client";

import { components } from "@fe-platform/tokens";
import { type ReactNode, useEffect, useRef } from "react";

const { bottomBar } = components;
const HEIGHT = "--bottom-bar-height";

export interface BottomBarProps {
  summary?: ReactNode;
  reason?: ReactNode;
  action: ReactNode;
}

export function BottomBar({ summary, reason, action }: BottomBarProps) {
  const bar = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const node = bar.current;
    if (!node) return;
    const root = document.documentElement;
    const publish = () =>
      root.style.setProperty(HEIGHT, `${node.offsetHeight}px`);
    publish();
    const observer = new ResizeObserver(publish);
    observer.observe(node);
    return () => {
      observer.disconnect();
      root.style.removeProperty(HEIGHT);
    };
  }, []);
  return (
    <>
      <div aria-hidden="true" className={bottomBar.spacer} />
      <div ref={bar} data-testid="bottom-bar" className={bottomBar.root}>
        <div className={bottomBar.inner}>
          {reason && <output className={bottomBar.reason}>{reason}</output>}
          <div className={bottomBar.row}>
            {summary && <div className={bottomBar.summary}>{summary}</div>}
            <div className={summary ? bottomBar.action : bottomBar.actionFull}>
              {action}
            </div>
          </div>
        </div>
      </div>
    </>
  );
}
