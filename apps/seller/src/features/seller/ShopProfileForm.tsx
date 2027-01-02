"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useLeaveGuard } from "@fe-platform/ui/adapters/useLeaveGuard";
import { FeaturedListingsPicker } from "./FeaturedListingsPicker";
import { ShopBannerField } from "./ShopBannerField";
import { ShopPlaceFields } from "./ShopPlaceFields";
import { updateShopAction } from "./actions";
import { TAGLINE_MAX, THEMES, validateTagline } from "./domain/shopBranding";
import { SHOP_NAME_MAX, validateShopName } from "./domain/shopName";
import {
  type ShopState,
  type ShopTheme,
  placeErrors,
} from "./domain/shopProfile";
import { useFocusFirstError } from "./useFocusFirstError";

export type ShopProfileInitial = ShopState & { bannerUrl: string };

export function ShopProfileForm({
  initial,
  titles,
  featuredLimit = null,
}: {
  initial: ShopProfileInitial;
  titles: Record<string, string>;
  featuredLimit?: number | null;
}) {
  const { bannerUrl, ...state } = initial;
  const [base, setBase] = useState<ShopState>(state);
  const [name, setName] = useState(state.name);
  const [place, setPlace] = useState({
    province: state.province,
    wardCode: state.wardCode,
  });
  const [banner, setBanner] = useState<{ key?: string; preview: string }>({
    preview: bannerUrl,
  });
  const [savedBanner, setSavedBanner] = useState(bannerUrl);
  const [tagline, setTagline] = useState(state.tagline);
  const [featured, setFeatured] = useState(state.featured);
  const [theme, setTheme] = useState<ShopTheme>(state.theme);
  const [touched, setTouched] = useState(false);
  const [serverError, setServerError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const { formRef, focusError } = useFocusFirstError();

  const invalid = validateShopName(name);
  const shown = touched ? invalid : null;
  const taglineInvalid = validateTagline(tagline);
  const taglineShown = touched ? taglineInvalid : null;
  const moved =
    place.province !== base.province || place.wardCode !== base.wardCode;
  const missing = moved ? placeErrors(place) : {};
  const dirty =
    moved ||
    banner.key !== undefined ||
    name !== base.name ||
    tagline !== base.tagline ||
    theme !== base.theme ||
    JSON.stringify(featured) !== JSON.stringify(base.featured);
  useLeaveGuard(dirty);

  function changeBanner(key: string, preview: string) {
    setBanner(
      key === "" && savedBanner === "" ? { preview: "" } : { key, preview },
    );
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setTouched(true);
    setServerError("");
    if (invalid || taglineInvalid || Object.keys(missing).length > 0) {
      focusError();
      return;
    }
    const ran = await run(() =>
      updateShopAction(base, {
        ...base,
        ...place,
        name,
        tagline,
        theme,
        featured,
        ...(banner.key !== undefined && { bannerKey: banner.key }),
      }),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.saved.version !== base.version && banner.key !== undefined) {
      setSavedBanner(banner.preview);
      setBanner({ preview: banner.preview });
    }
    setBase(res.saved);
    if (res.ok) {
      setName(res.saved.name);
      setTagline(res.saved.tagline);
      toast.success("Đã lưu thông tin gian hàng");
    } else {
      setServerError(res.error);
    }
  }

  return (
    <Card>
      <CardContent>
        <form
          ref={formRef}
          onSubmit={submit}
          noValidate
          className="max-w-xl space-y-4"
        >
          <Input
            required
            label="Tên gian hàng"
            error={shown ?? undefined}
            helperText={
              shown
                ? undefined
                : `Hiển thị trên trang gian hàng và trang sản phẩm. Tối đa ${SHOP_NAME_MAX} ký tự. ${[...name].length}/${SHOP_NAME_MAX}`
            }
            id="shop-display-name"
            name="name"
            value={name}
            disabled={pending}
            onChange={(e) => setName(e.target.value)}
            onBlur={() => setTouched(true)}
            placeholder="VD: Nhà Sách An Nhiên"
          />
          <ShopPlaceFields
            value={place}
            onChange={setPlace}
            errors={touched ? missing : {}}
          />
          <ShopBannerField
            shopId={base.shopId}
            value={banner.preview}
            onChange={changeBanner}
          />
          <Input
            label="Tagline"
            error={taglineShown ?? undefined}
            helperText={`${[...tagline].length}/${TAGLINE_MAX}`}
            id="shop-tagline"
            name="tagline"
            value={tagline}
            disabled={pending}
            onChange={(e) => setTagline(e.target.value)}
            onBlur={() => setTouched(true)}
          />
          <FeaturedListingsPicker
            value={featured}
            titles={titles}
            limit={featuredLimit}
            onChange={setFeatured}
          />
          <Select
            label="Giao diện"
            id="shop-theme"
            name="theme"
            value={theme}
            disabled={pending}
            options={THEMES.map((t) => ({
              value: t,
              label: labelOf("shopTheme", t),
            }))}
            onChange={(e) => setTheme(e.target.value as ShopTheme)}
          />
          {serverError && <Alert type="error" description={serverError} />}
          <Button type="submit" isLoading={pending}>
            Lưu thay đổi
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
