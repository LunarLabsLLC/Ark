import { readFileSync } from "node:fs";

const nav = {
  overview: "house",
  storage: "hard-drives",
  activity: "pulse",
  settings: "gear",
  administration: "user-gear",
};

const controls = {
  ...nav,
  organization: "buildings",
  user: "user",
  theme: "circle-half",
  menu: "list",
  forward: "arrow-right",
  refresh: "arrows-clockwise",
  search: "magnifying-glass",
  fingerprint: "fingerprint",
  signOut: "sign-out",
  copy: "copy",
  check: "check",
  failed: "x-circle",
  denied: "prohibit",
  caution: "warning",
  untested: "clock",
  unknown: "warning",
  add: "plus",
  history: "minus-circle",
};

export type IconName = keyof typeof controls;

export function sprite() {
  const symbols: string[] = [];
  for (const [weight, icons] of [
    ["regular", controls],
    ["fill", nav],
    ["duotone", nav],
  ] as const) {
    for (const [name, glyph] of Object.entries(icons)) {
      const file = weight === "regular" ? glyph : `${glyph}-${weight}`;
      const svg = readFileSync(`node_modules/@phosphor-icons/core/assets/${weight}/${file}.svg`, "utf8");
      symbols.push(
        svg
          .replace(/^<svg .*?>/, `<symbol id="${name}-${weight}" viewBox="0 0 256 256">`)
          .replace("</svg>", "</symbol>"),
      );
    }
  }
  return `<svg xmlns="http://www.w3.org/2000/svg">${symbols.join("")}</svg>`;
}
