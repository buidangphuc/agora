import { primitives, semanticNames, shadowNames } from "./index.mjs";
import { colorVar, px } from "./resolve.mjs";

const colors = Object.fromEntries(
  semanticNames().map((name) => [name, colorVar(name)]),
);

/** @param {Record<string, number>} scale */
function pxScale(scale) {
  return Object.fromEntries(Object.entries(scale).map(([k, v]) => [k, px(v)]));
}

/**
 * @param {{ addUtilities: (u: Record<string, Record<string, string>>) => void }} api
 */
function safeArea({ addUtilities }) {
  addUtilities({
    ".pt-safe": { paddingTop: "env(safe-area-inset-top)" },
    ".pb-safe": { paddingBottom: "env(safe-area-inset-bottom)" },
    ".h-bottom-bar": { height: "var(--bottom-bar-height, 0px)" },
    ".bottom-bar-offset": { bottom: "var(--bottom-bar-height, 0px)" },
  });
}

const preset = {
  theme: {
    colors: { transparent: "transparent", current: "currentColor", ...colors },
    spacing: pxScale(primitives.space),
    borderRadius: pxScale(primitives.radius),
    fontSize: Object.fromEntries(
      Object.entries(primitives.fontSize).map(([k, [size, lineHeight]]) => [
        k,
        [px(size), px(lineHeight)],
      ]),
    ),
    fontFamily: primitives.fontFamily,
    screens: pxScale(primitives.breakpoint),
    minHeight: { touch: px(primitives.touchTarget) },
    extend: {
      zIndex: Object.fromEntries(
        Object.entries(primitives.layer).map(([k, v]) => [k, String(v)]),
      ),
      minWidth: { touch: px(primitives.touchTarget) },
      width: { sidebar: px(primitives.sidebar) },
    },
    aspectRatio: {
      auto: "auto",
      square: "1 / 1",
      video: "16 / 9",
      "4/3": "4 / 3",
      "3/4": "3 / 4",
      "2/1": "2 / 1",
    },
    boxShadow: {
      none: "none",
      ...Object.fromEntries(
        shadowNames().map((n) => [n, `var(--shadow-${n})`]),
      ),
    },
  },
  plugins: [safeArea],
};

export default preset;
