import { withoutAdapters } from "@fe-platform/config/tailwind";

export default {
  ...withoutAdapters(["FormItem", "Spin"]),
  safelist: ["ring"],
};
