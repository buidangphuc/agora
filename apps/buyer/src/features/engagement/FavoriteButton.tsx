"use client";

import { ActionError } from "@/components/ActionError";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { unstable_rethrow, usePathname, useRouter } from "next/navigation";
import { useContext, useEffect, useState, useTransition } from "react";

import { trackEcommerce } from "@fe-platform/analytics";
import { loginPath } from "@fe-platform/session/return-url";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import {
  HeartsContext,
  useHeartStore,
  useNamedSaved,
} from "./FavoritesProvider";
import { addFavoriteAction, removeFavoriteAction } from "./actions";

export function FavoriteButton({
  id,
  initial,
}: { id: string; initial?: boolean }) {
  const standalone = useHeartStore(null, false);
  const store = useContext(HeartsContext) ?? standalone;
  const start = useNamedSaved().has(id) ? true : initial;
  const saved =
    store.changes[id] ?? start ?? store.seeds[id] ?? store.loaded?.has(id);
  const [, startTransition] = useTransition();
  const toast = useToast();
  const router = useRouter();
  const pathname = usePathname();

  const [failure, setFailure] = useState("");
  const { seed } = store;
  useEffect(() => {
    if (start !== undefined) seed(id, start);
  }, [id, start, seed]);

  function toggle(e: React.MouseEvent) {
    e.preventDefault();
    e.stopPropagation();
    if (!store.signedIn) {
      router.push(loginPath(`${pathname}${window.location.search}`));
      return;
    }
    const next = !saved;
    const before = store.changes[id];
    store.change(id, next);
    store.setPending(id, true);
    setFailure("");
    startTransition(async () => {
      try {
        if (next) {
          await addFavoriteAction(id);
          trackEcommerce("add_to_wishlist", { items: [{ itemId: id }] });
          toast.success("✓ Đã thêm sản phẩm vào mục Yêu Thích!");
        } else {
          await removeFavoriteAction(id);
          toast.info("Đã bỏ thích sản phẩm.");
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        store.change(id, before);
        setFailure(GENERIC_ERROR_MESSAGE);
      } finally {
        store.setPending(id, false);
      }
    });
  }

  return (
    <span className="relative inline-block">
      <button
        type="button"
        onClick={toggle}
        disabled={store.pending[id] ?? false}
        aria-label={saved ? "Bỏ thích" : "Yêu thích"}
        aria-pressed={saved}
        className="group/heart -m-2 grid h-11 w-11 place-items-center"
      >
        <span
          className={`grid h-7 w-7 place-items-center rounded-full text-xs leading-none text-text-inverse transition shadow-xs ${
            saved
              ? "bg-action-danger"
              : "bg-text-primary/30 backdrop-blur-xs group-hover/heart:bg-text-primary/50"
          }`}
        >
          {saved ? "♥" : "♡"}
        </span>
      </button>
      <ActionError message={failure} floating />
    </span>
  );
}
