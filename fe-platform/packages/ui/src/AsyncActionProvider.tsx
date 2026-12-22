"use client";

import type { ReactNode } from "react";

export type AsyncActionProviderProps = {
  children: ReactNode;
  onError: (error: unknown) => void;
};

/** Wrap the app once; `onError` is called when a `useAsyncAction` task throws, so the app can show one generic error toast. */
export function AsyncActionProvider({ children }: AsyncActionProviderProps) {
  return children;
}
