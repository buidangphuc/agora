"use client";

import {
  type ReactNode,
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";

import { savedListingIdsAction } from "./actions";

interface Hearts {
  owner: string | null;
  loaded: ReadonlySet<string> | null;
  seeds: Readonly<Record<string, boolean>>;
  changes: Readonly<Record<string, boolean | undefined>>;
  pending: Readonly<Record<string, boolean>>;
}

const emptyHearts = (owner: string | null): Hearts => ({
  owner,
  loaded: null,
  seeds: {},
  changes: {},
  pending: {},
});

export function useHeartStore(userId: string | null, read: boolean) {
  const [state, setState] = useState(() => emptyHearts(userId));
  if (state.owner !== userId) setState(emptyHearts(userId));
  const hearts = state.owner === userId ? state : emptyHearts(userId);

  const update = useCallback(
    (next: (current: Hearts) => Partial<Hearts>) =>
      setState((previous) =>
        previous.owner === userId
          ? { ...previous, ...next(previous) }
          : previous,
      ),
    [userId],
  );

  useEffect(() => {
    if (!read || userId === null) return;
    let stale = false;
    savedListingIdsAction().then(
      (ids) => {
        if (!stale) update(() => ({ loaded: new Set(ids) }));
      },
      () => {},
    );
    return () => {
      stale = true;
    };
  }, [read, userId, update]);

  const actions = useMemo(
    () => ({
      seed: (id: string, saved: boolean) =>
        update((c) => ({ seeds: { ...c.seeds, [id]: saved } })),
      change: (id: string, saved: boolean | undefined) =>
        update((c) => ({ changes: { ...c.changes, [id]: saved } })),
      setPending: (id: string, pending: boolean) =>
        update((c) => ({ pending: { ...c.pending, [id]: pending } })),
    }),
    [update],
  );

  return { signedIn: read ? userId !== null : true, ...hearts, ...actions };
}

export type HeartStore = ReturnType<typeof useHeartStore>;

export const HeartsContext = createContext<HeartStore | null>(null);

const SavedContext = createContext<ReadonlySet<string>>(new Set());

export const useNamedSaved = () => useContext(SavedContext);

export function FavoritesProvider({
  userId,
  children,
}: { userId: string | null; children: ReactNode }) {
  const store = useHeartStore(userId, true);
  return (
    <HeartsContext.Provider value={store}>{children}</HeartsContext.Provider>
  );
}

export function SavedListings({
  ids,
  children,
}: { ids: string[]; children: ReactNode }) {
  const saved = useMemo(() => new Set(ids), [ids]);
  return (
    <SavedContext.Provider value={saved}>{children}</SavedContext.Provider>
  );
}
