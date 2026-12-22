"use client";

import { type ReactNode, createContext, useContext } from "react";

export type AsyncActionProviderProps = {
  children: ReactNode;
  onError: (error: unknown) => void;
};

const AsyncActionContext = createContext<
  AsyncActionProviderProps["onError"] | null
>(null);

/** Wrap the app once; `onError` is called when a `useAsyncAction` task throws, so the app can show one generic error toast. */
export function AsyncActionProvider({
  children,
  onError,
}: AsyncActionProviderProps) {
  return (
    <AsyncActionContext.Provider value={onError}>
      {children}
    </AsyncActionContext.Provider>
  );
}

export function useAsyncActionErrorHandler() {
  return useContext(AsyncActionContext);
}
