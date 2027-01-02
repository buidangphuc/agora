"use client";

import { LinkButton } from "@/features/seller/LinkButton";
import { buyerAppUrl } from "@/lib/apps";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Result } from "@fe-platform/ui/adapters/Result";
import { MagicListingAssist } from "./MagicListingAssist";
import type { CountryOption } from "./domain/countries";
import { AttributesSection } from "./form/AttributesSection";
import { BasicsSection } from "./form/BasicsSection";
import { ImagesSection } from "./form/ImagesSection";
import { PriceStockSection } from "./form/PriceStockSection";
import { StatusSection } from "./form/StatusSection";
import { VariantsSection } from "./form/VariantsSection";
import type {
  BrandOption,
  CategoryOption,
  ListingDefaults,
} from "./form/types";
import { useImageUpload } from "./form/useImageUpload";
import { useListingForm } from "./form/useListingForm";

export type {
  CategoryOption,
  FormVariant,
  ListingDefaults,
} from "./form/types";

/**
 * Listing studio (Ant Pro Basic/Advanced Form): Card sections of FormItems over
 * controlled state. Required fields validate on blur and submit and again from
 * the server SellState; submit is pending and non-repeatable. The hidden
 * `id`, `imageKeys` and `variants` inputs and saveListingAction are unchanged.
 */
export function ListingForm({
  listingId,
  defaults = {},
  categories = [],
  brands = [],
  countries = [],
  submitLabel = "Lưu & Hiển Thị Bán",
  readOnly = false,
}: {
  listingId?: string;
  defaults?: ListingDefaults;
  categories?: CategoryOption[];
  brands?: BrandOption[];
  countries?: CountryOption[];
  submitLabel?: string;
  /** Banned or held listings: fields disabled, no Save. */
  readOnly?: boolean;
}) {
  const upload = useImageUpload(defaults);
  const { imageKeys, uploading } = upload;
  const form = useListingForm(
    listingId,
    defaults,
    uploading,
    imageKeys,
    readOnly,
  );
  const { id, isEdit, title, categoryId, stock, state, pending } = form;

  const serverBanner = !state.ok && (state.error ?? state.message);

  // Created: a success Result replaces the form (no accidental re-submit).
  if (state.ok && !id) {
    return (
      <Result
        status="success"
        title="Đã đăng bán sản phẩm"
        subTitle={state.message}
        extra={
          <>
            <LinkButton href="/seller/products" variant="primary">
              Xem danh sách
            </LinkButton>
            {state.id && (
              <LinkButton href={buyerAppUrl(`/listing/${state.id}`)}>
                Xem sản phẩm
              </LinkButton>
            )}
          </>
        }
      />
    );
  }

  return (
    <form
      ref={form.formRef}
      onSubmit={form.onSubmit}
      noValidate
      className="space-y-6"
    >
      <input type="hidden" name="brandCode" value={form.sentBrandCode} />
      <input type="hidden" name="brandOther" value={form.sentBrandOther} />
      <input type="hidden" name="id" value={id} />
      {isEdit && <input type="hidden" name="stock" value={stock} />}
      {isEdit && (
        <input
          type="hidden"
          name="variantStockDeltas"
          value={JSON.stringify(form.variantStockDeltas)}
        />
      )}
      <input type="hidden" name="imageKeys" value={JSON.stringify(imageKeys)} />
      <input
        type="hidden"
        name="variants"
        value={JSON.stringify(form.sentVariants)}
      />

      {serverBanner && (
        <div ref={form.alertRef} tabIndex={-1}>
          <Alert type="error" description={serverBanner} />
        </div>
      )}
      {serverBanner && state.upgradeUrl && (
        <Link href={state.upgradeUrl}>Nâng cấp gói</Link>
      )}
      {serverBanner && state.refusal === "shop_required" && (
        <Link href="/seller/shop">Mở gian hàng</Link>
      )}
      {serverBanner && state.refusal === "not_selling" && (
        <Button type="submit" variant="outline" value="save-draft">
          Lưu bản nháp
        </Button>
      )}

      <MagicListingAssist
        title={title}
        categoryId={categoryId}
        listingId={listingId}
        onDraft={form.startDraft}
        onApply={form.applyDraft}
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3 lg:items-start">
        <fieldset
          disabled={pending || readOnly}
          className="m-0 min-w-0 space-y-6 border-0 p-0 lg:col-span-2"
        >
          <BasicsSection form={form} categories={categories} />
          <ImagesSection upload={upload} />
          <AttributesSection
            form={form}
            brands={brands}
            countries={countries}
          />
          <PriceStockSection form={form} />
          <VariantsSection form={form} />
        </fieldset>
        <fieldset
          disabled={pending || readOnly}
          className="m-0 min-w-0 space-y-6 border-0 p-0 lg:sticky lg:top-6"
        >
          <StatusSection form={form} />
        </fieldset>
      </div>

      {state.ok && state.inReview && (
        <Alert type="info" description={state.message} />
      )}

      {/* Sticky on mobile so Save stays reachable; inline from md up. */}
      <div className="sticky bottom-0 z-20 -mx-4 flex items-center justify-end gap-3 border-t border-border-subtle bg-surface-card px-4 py-3 shadow-card md:static md:mx-0 md:rounded-2xl md:border md:px-6 md:py-4">
        <Link href="/seller/products" variant="outline">
          Hủy
        </Link>
        {!readOnly && (
          <Button type="submit" isLoading={pending} disabled={uploading}>
            {submitLabel}
          </Button>
        )}
      </div>
    </form>
  );
}
