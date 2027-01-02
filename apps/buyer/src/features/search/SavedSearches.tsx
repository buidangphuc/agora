"use client";

import { unstable_rethrow } from "next/navigation";

import { ActionError } from "@/components/ActionError";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { useAsyncAction } from "@fe-platform/ui";
import NextLink from "next/link";
import { useState } from "react";

import type { ViewSavedSearch } from "@/lib/gateway/search";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { focusRing } from "@fe-platform/ui/adapters/focus";
import { deleteSavedSearchAction, saveSearchAction } from "./actions";
import { savedSearchHref } from "./domain/url";

/**
 * "Tìm kiếm đã lưu" panel: save the current query and re-run / delete saved
 * ones, through search via server actions. Saving shows a pending state
 * (button `isLoading`, width kept), is disabled while pending or without a
 * keyword, and ends in a success toast or a message in place.
 */
export function SavedSearches({
  currentQuery,
  currentFiltersJson = "",
  initialSaved,
}: {
  currentQuery: string;
  currentFiltersJson?: string;
  initialSaved: ViewSavedSearch[];
}) {
  const [saved, setSaved] = useState(initialSaved);
  const saving = useAsyncAction();
  const removal = useAsyncAction();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  async function save() {
    setFailure("");
    await saving.run(async () => {
      try {
        const res = await saveSearchAction(currentQuery, currentFiltersJson);
        if (res.ok && res.data) {
          const created = res.data;
          setSaved((prev) => [
            created,
            ...prev.filter((s) => s.id !== created.id),
          ]);
          toast.success("Đã lưu tìm kiếm.");
        } else if (!res.ok) {
          setFailure(res.error || GENERIC_ERROR_MESSAGE);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        setFailure(GENERIC_ERROR_MESSAGE);
      }
    });
  }

  async function remove(id: string) {
    setFailure("");
    await removal.run(async () => {
      const before = saved;
      setSaved((prev) => prev.filter((s) => s.id !== id));
      try {
        const res = await deleteSavedSearchAction(id);
        if (res.ok) {
          toast.success("Đã xóa tìm kiếm.");
        } else {
          setSaved(before);
          setFailure(res.error || GENERIC_ERROR_MESSAGE);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        setSaved(before);
        setFailure(GENERIC_ERROR_MESSAGE);
      }
    });
  }

  return (
    <Card padded>
      <div className="space-y-3 text-sm">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-base font-semibold text-text-primary">
            Tìm kiếm đã lưu
          </span>
          <Button
            size="sm"
            variant="outline"
            onClick={save}
            isLoading={saving.isRunning}
            disabled={
              !currentQuery.trim() ||
              [...currentQuery.trim()].length >
                FIELD_LIMITS["search.saved_query"].max
            }
          >
            Lưu tìm kiếm này
          </Button>
        </div>
        <ActionError message={failure} />
        {saved.length === 0 ? (
          <p className="text-sm text-text-secondary">
            Chưa có tìm kiếm nào được lưu.
          </p>
        ) : (
          <ul className="space-y-1">
            {saved.map((s) => (
              <li key={s.id} className="flex items-center gap-2">
                <NextLink
                  href={savedSearchHref(s.query, s.filtersJson)}
                  className={`flex min-h-touch min-w-0 flex-1 items-center truncate rounded-xl px-3 text-text-link transition duration-150 hover:bg-surface-muted hover:text-text-link-hover ${focusRing}`}
                >
                  <span className="truncate">{s.query || "(tất cả)"}</span>
                </NextLink>
                <Button
                  size="xs"
                  variant="ghost"
                  onClick={() => remove(s.id)}
                  disabled={removal.isRunning}
                  aria-label={`Xóa tìm kiếm ${s.query}`}
                >
                  Xóa
                </Button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}
