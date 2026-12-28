"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { FeaturedListingsPicker } from "./FeaturedListingsPicker";
import { ShopBannerField } from "./ShopBannerField";
import { ShopPlaceFields } from "./ShopPlaceFields";
import { updateShopAction } from "./actions";
import { THEMES, validateTagline } from "./domain/shopBranding";
import { SHOP_NAME_MAX, validateShopName } from "./domain/shopName";
import {
  type ShopState,
  type ShopTheme,
  placeErrors,
} from "./domain/shopProfile";

export type ShopProfileInitial = ShopState & { bannerUrl: string };

const THEME_LABELS: Record<string, string> = {
  default: "Mặc định",
  dark: "Tối",
  festive: "Lễ hội",
};

export function ShopProfileForm({
  initial,
  titles,
}: {
  initial: ShopProfileInitial;
  titles: Record<string, string>;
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

  const invalid = validateShopName(name);
  const shown = touched ? invalid : null;
  const taglineInvalid = validateTagline(tagline);
  const taglineShown = touched ? taglineInvalid : null;
  const moved =
    place.province !== base.province || place.wardCode !== base.wardCode;
  const missing = moved ? placeErrors(place) : {};

  function changeBanner(key: string, preview: string) {
    setBanner(
      key === "" && savedBanner === "" ? { preview: "" } : { key, preview },
    );
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setTouched(true);
    setServerError("");
    if (invalid || taglineInvalid || Object.keys(missing).length > 0) return;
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
      toast.error(res.error);
    }
  }

  return (
    <Card>
      <CardContent>
        <form onSubmit={submit} noValidate className="max-w-xl space-y-4">
          <Input
            required
            label="Tên gian hàng"
            error={shown ?? undefined}
            helperText={
              shown
                ? undefined
                : `Hiển thị trên trang gian hàng và trang sản phẩm. Tối đa ${SHOP_NAME_MAX} ký tự.`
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
              label: THEME_LABELS[t] ?? t,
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
