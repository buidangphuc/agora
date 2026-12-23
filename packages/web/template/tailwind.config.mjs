import tokens from "@fe-platform/tokens/preset";

export default {
  presets: [tokens],
  content: [
    "./app/**/*.{ts,tsx}",
    "./components/**/*.{ts,tsx}",
    "../ui/src/*.{ts,tsx}",
    "../tokens/src/tokens.mjs",
  ],
};
