type Raw = Record<string, string | string[] | undefined>;

export type Trail = Partial<
  Pick<Raw, "back" | "page" | "items_back" | "items_page">
>;

export const trailOf = (sp: Raw): Trail => ({
  back: sp.back,
  page: sp.page,
  items_back: sp.items_back,
  items_page: sp.items_page,
});
