import { withoutAdapters } from "@fe-platform/config/tailwind";

export default {
  ...withoutAdapters(["FormItem", "Radio", "Spin", "focus"]),
  safelist: ["ring"],
};
