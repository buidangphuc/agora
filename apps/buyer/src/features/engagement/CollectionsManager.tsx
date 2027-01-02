"use client";

import { ActionError } from "@/components/ActionError";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useState } from "react";

import type { ViewCollection } from "@/lib/gateway/engagement";
import { Badge } from "@fe-platform/ui/adapters/Badge";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createCollectionResultAction } from "./actions";

/**
 * Wishlist collections panel on the favorites page: create a named collection
 * and see existing ones. Item add/remove happens from the listing page via
 * AddToCollectionButton.
 */
export function CollectionsManager({
  initialCollections,
}: {
  initialCollections: ViewCollection[];
}) {
  const [collections, setCollections] =
    useState<ViewCollection[]>(initialCollections);
  const [name, setName] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  function handleCreate(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) return;
    setFailure("");
    void run(async () => {
      const res = await createCollectionResultAction(trimmed);
      if (res.ok && res.data) {
        const created = res.data;
        setCollections((prev) => [created, ...prev]);
        setName("");
        toast.success(`Đã tạo bộ sưu tập "${trimmed}".`);
      } else if (!res.ok) {
        setFailure(res.error);
      }
    });
  }

  return (
    <Card>
      <CardHeader>
        <div>
          <h2 className="text-base font-semibold text-text-primary">
            Bộ sưu tập của tôi
          </h2>
          <p className="mt-0.5 text-xs text-text-secondary">
            Nhóm các sản phẩm yêu thích thành danh sách riêng để dễ theo dõi.
          </p>
        </div>
      </CardHeader>
      <CardContent>
        <div className="space-y-4">
          <form
            aria-label="Tạo bộ sưu tập"
            onSubmit={handleCreate}
            className="flex flex-col gap-2 sm:flex-row"
          >
            <div className="flex-1">
              <Input
                label="Tên bộ sưu tập"
                type="text"
                value={name}
                maxLength={FIELD_LIMITS["engagement.collection_name"].max}
                onChange={(e) => setName(e.target.value)}
                placeholder="Tên bộ sưu tập mới…"
              />
            </div>
            <Button
              type="submit"
              isLoading={pending}
              disabled={!name.trim()}
              fullWidth="mobile"
            >
              Tạo mới
            </Button>
          </form>
          <ActionError message={failure} />

          {collections.length === 0 ? (
            <p className="py-2 text-sm text-text-secondary">
              Bạn chưa có bộ sưu tập nào. Tạo một bộ sưu tập để bắt đầu nhé.
            </p>
          ) : (
            <ul className="divide-y divide-border-subtle">
              {collections.map((c) => (
                <li
                  key={c.id}
                  data-testid="collection-row"
                  data-name={c.name}
                  className="flex items-center justify-between gap-3 py-3"
                >
                  <span className="flex min-h-10 min-w-0 items-center truncate text-sm font-medium text-text-primary">
                    <Link
                      href={`/favorites?collection=${c.id}`}
                      variant="subtle"
                    >
                      {c.name}
                    </Link>
                  </span>
                  <Badge variant="neutral">{c.itemCount} sản phẩm</Badge>
                </li>
              ))}
            </ul>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
