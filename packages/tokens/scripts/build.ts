import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

type Alpha = { of: string; alpha: number };
type Theme = { label: string; scheme: "light" | "dark"; color: Record<string, string | Alpha> };
type Mode = { selector: string; media?: string; set: Record<string, string | number> };
type Source = {
  prefix: string;
  brand: string;
  scale: Record<string, Record<string, string | number>>;
  modes: Record<string, Mode>;
  themes: Record<string, Theme>;
};
type Resolved = { css: Record<string, string>; hex: Record<string, string>; alpha: Record<string, Alpha> };
type Check = { foreground: string; background: string; pair: [string, string]; required: number; ratio: number };
type Matrix = [number, number, number][];

const file = (relative: string) => fileURLToPath(new URL(relative, import.meta.url));
const SOURCE: Source = JSON.parse(readFileSync(file("../tokens.json"), "utf8"));
const BRAND = JSON.parse(readFileSync(file(`../${SOURCE.brand}`), "utf8"));
const STYLESHEET = file("../tokens.css");
const REPORT = file("../../../docs/design/contrast.md");
const GROUNDS = ["bg-canvas", "bg-sunken", "bg-surface", "bg-raised"];
const STATES = ["bg-hover", "bg-active"];
const SELECTED = ["bg-selected", "bg-selected-hover"];
const TONES = ["accent", "success", "caution", "danger", "info"];
const TILES = ["neutral", "sky", "indigo", "violet", "orchid"];
const SERIES = ["series-1", "series-2", "series-3", "series-4", "series-5", "series-other"];
const ROW_TEXT = ["text-primary", "text-secondary", ...TONES.map((tone) => `${tone}-text`)];
const VISION: Record<string, Matrix> = {
  Protanopia: [[0.152286, 1.052583, -0.204868], [0.114503, 0.786281, 0.099216], [-0.003882, -0.048116, 1.051998]],
  Deuteranopia: [[0.367322, 0.860646, -0.227968], [0.280085, 0.672501, 0.047413], [-0.01182, 0.04294, 0.968881]],
  Tritanopia: [[1.255528, -0.076749, -0.178779], [-0.078411, 0.930809, 0.147602], [0.004733, 0.691367, 0.3039]],
};
const VISION_PAIRS = [
  ["accent-solid", "danger-solid"],
  ["accent-solid", "success-solid"],
  ["success-solid", "danger-solid"],
  ["success-solid", "caution-solid"],
  ["caution-solid", "danger-solid"],
];

const name = (token: string) => `--${SOURCE.prefix}-${token}`;
const channels = (hex: string) => [1, 3, 5].map((start) => Number.parseInt(hex.slice(start, start + 2), 16));

function brandColour(reference: string): string {
  const found = reference
    .slice(1)
    .split(".")
    .reduce((node: unknown, key) => (node as Record<string, unknown> | undefined)?.[key], BRAND);
  if (typeof found !== "string") throw new Error(`${reference} is not a colour in ${SOURCE.brand}`);
  return found;
}

function resolve(theme: Theme): Resolved {
  const out: Resolved = { css: {}, hex: {}, alpha: {} };
  for (const [key, value] of Object.entries(theme.color)) {
    if (typeof value === "string") out.hex[key] = value.startsWith("@") ? brandColour(value) : value;
  }
  for (const [key, value] of Object.entries(theme.color)) {
    if (typeof value === "string") {
      out.css[key] = out.hex[key];
      continue;
    }
    const base = value.of.startsWith("#") ? value.of : out.hex[value.of];
    out.alpha[key] = { of: base, alpha: value.alpha };
    out.css[key] = `rgb(${channels(base).join(" ")} / ${value.alpha})`;
  }
  return out;
}

function composite(layer: Alpha, ground: string): string {
  const under = channels(ground);
  const mixed = channels(layer.of).map((value, index) => Math.round(value * layer.alpha + under[index] * (1 - layer.alpha)));
  return `#${mixed.map((value) => value.toString(16).padStart(2, "0").toUpperCase()).join("")}`;
}

function linear(hex: string): number[] {
  return channels(hex).map((value) => {
    const unit = value / 255;
    return unit <= 0.04045 ? unit / 12.92 : ((unit + 0.055) / 1.055) ** 2.4;
  });
}

function luminance(hex: string): number {
  const [r, g, b] = linear(hex);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(first: string, second: string): number {
  const [light, dark] = [luminance(first), luminance(second)].sort((a, b) => b - a);
  return (light + 0.05) / (dark + 0.05);
}

function oklab(rgb: number[]): number[] {
  const [r, g, b] = rgb.map((value) => Math.min(1, Math.max(0, value)));
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

function distance(first: string, second: string, matrix?: Matrix): number {
  const [a, b] = [first, second].map((hex) => {
    const rgb = linear(hex);
    return oklab(matrix ? matrix.map((row) => row.reduce((sum, weight, index) => sum + weight * rgb[index], 0)) : rgb);
  });
  return Math.hypot(...a.map((value, index) => value - b[index]));
}

function checks(theme: Resolved): Check[] {
  const { hex, alpha } = theme;
  const rows: Check[] = [];
  const add = (foreground: string, background: string, required: number, ground: string) =>
    rows.push({ foreground, background, pair: [hex[foreground], ground], required, ratio: contrast(hex[foreground], ground) });
  for (const ground of GROUNDS) {
    for (const text of ["text-primary", "text-secondary", "text-tertiary"]) add(text, `\`${ground}\``, 4.5, hex[ground]);
    for (const edge of ["border-control", "focus", ...SERIES]) add(edge, `\`${ground}\``, 3, hex[ground]);
    for (const tone of TONES) {
      add(`${tone}-text`, `\`${ground}\``, 4.5, hex[ground]);
      add(`${tone}-border`, `\`${ground}\``, 3, hex[ground]);
    }
  }
  for (const tone of TONES) {
    for (const fill of ["subtle", "subtle-hover"]) add(`${tone}-text`, `\`${tone}-${fill}\``, 4.5, hex[`${tone}-${fill}`]);
    for (const fill of ["solid", "solid-hover", "solid-active"]) add(`${tone}-on-solid`, `\`${tone}-${fill}\``, 4.5, hex[`${tone}-${fill}`]);
  }
  for (const tile of TILES) add(`tile-${tile}-fg`, `\`tile-${tile}-bg\``, 4.5, hex[`tile-${tile}-bg`]);
  add("text-inverse", "`bg-inverse`", 4.5, hex["bg-inverse"]);
  for (const ground of GROUNDS) {
    for (const state of STATES) {
      const mixed = composite(alpha[state], hex[ground]);
      for (const text of ROW_TEXT) add(text, `\`${state}\` over \`${ground}\``, 4.5, mixed);
      add("border-control", `\`${state}\` over \`${ground}\``, 3, mixed);
    }
  }
  for (const ground of SELECTED) {
    for (const text of ROW_TEXT) add(text, `\`${ground}\``, 4.5, hex[ground]);
    add("border-control", `\`${ground}\``, 3, hex[ground]);
  }
  return rows;
}

function block(selector: string, lines: string[], indent = ""): string {
  return [`${indent}${selector.replaceAll("\n", `\n${indent}`)} {`, ...lines.map((line) => `${indent}  ${line}`), `${indent}}`].join("\n");
}

function wrapped(media: string | undefined, selector: string, lines: string[]): string {
  return media ? `@media ${media} {\n${block(selector, lines, "  ")}\n}` : block(selector, lines);
}

function stylesheet(themes: Record<string, Resolved>): string {
  const scale = Object.entries(SOURCE.scale).flatMap(([group, values]) =>
    Object.entries(values).map(([key, value]) => `${name(key === "DEFAULT" ? group : `${group}-${key}`)}: ${value};`),
  );
  const known = new Set(scale.map((line) => line.slice(0, line.indexOf(":"))));
  const modes = Object.entries(SOURCE.modes).map(([mode, { media, selector, set }]) => {
    const unknown = Object.keys(set).filter((key) => !known.has(name(key)));
    if (unknown.length) throw new Error(`mode ${mode} sets tokens that do not exist: ${unknown.join(", ")}`);
    return wrapped(media, selector, Object.entries(set).map(([key, value]) => `${name(key)}: ${value};`));
  });
  const colours = (theme: string) => [
    `color-scheme: ${SOURCE.themes[theme].scheme};`,
    ...Object.entries(themes[theme].css).map(([key, value]) => `${name(key)}: ${value};`),
  ];
  return `${[
    block(":root", scale),
    ...modes,
    block(':root,\n[data-theme="light"]', colours("light")),
    block('[data-theme="dark"]', colours("dark")),
    wrapped("(prefers-color-scheme: dark)", ":root:not([data-theme])", colours("dark")),
  ].join("\n\n")}\n`;
}

function report(themes: Record<string, Resolved>, results: Record<string, Check[]>): string {
  const lines = [
    "# Ark colour contrast",
    "",
    "Generated by `packages/tokens/scripts/build.ts` from `packages/tokens/tokens.json` and `packages/brand/design/colors.json`. Do not edit by hand.",
    "",
    "Ratios are WCAG 2.2 relative-luminance contrast. Text needs 4.5:1. Marks without a label and the edge that identifies a control (`border-control`) need 3:1.",
    "",
    "Hovered and pressed grounds are the translucent `bg-hover` and `bg-active` layers flattened over each of the four grounds. Row text and `border-control` are checked on every one of them, and on both selected grounds. Ratios are compared before rounding, so a pair printed as 3.00 has passed. `text-tertiary` is not checked on hovered, pressed or selected grounds: `DESIGN.md` does not allow it there.",
    "",
  ];
  for (const [theme, rows] of Object.entries(results)) {
    lines.push(`## ${SOURCE.themes[theme].label}`, "", "| Foreground | Background | Ratio | Needs | Result |", "| --- | --- | --- | --- | --- |");
    for (const { foreground, background, pair, required, ratio } of rows) {
      lines.push(`| \`${foreground}\` ${pair[0]} | ${background} ${pair[1]} | ${ratio.toFixed(2)} | ${required} | ${ratio >= required ? "pass" : "FAIL"} |`);
    }
    lines.push("");
  }
  lines.push(
    "## Colour vision",
    "",
    "OKLab distance between filled tones, in normal vision and under the three dichromacy matrices of Machado, Oliveira and Fernandes (2009) at full severity. Below 0.10 the two fills are hard to tell apart by colour, so the pair must differ by icon and word, which every status in Ark does.",
    "",
  );
  for (const theme of Object.keys(themes)) {
    lines.push(`### ${SOURCE.themes[theme].label}`, "", `| Pair | Normal | ${Object.keys(VISION).join(" | ")} |`, `| --- | --- | ${Object.keys(VISION).map(() => "---").join(" | ")} |`);
    for (const [first, second] of VISION_PAIRS) {
      const [a, b] = [themes[theme].hex[first], themes[theme].hex[second]];
      const cells = [distance(a, b), ...Object.values(VISION).map((matrix) => distance(a, b, matrix))];
      lines.push(`| \`${first}\` and \`${second}\` | ${cells.map((cell) => cell.toFixed(2)).join(" | ")} |`);
    }
    lines.push("");
  }
  return lines.join("\n");
}

const themes = Object.fromEntries(Object.entries(SOURCE.themes).map(([theme, source]) => [theme, resolve(source)]));
const results = Object.fromEntries(Object.entries(themes).map(([theme, resolved]) => [theme, checks(resolved)]));
const css = stylesheet(themes);
const failed = Object.entries(results).flatMap(([theme, rows]) => rows.filter((row) => row.ratio < row.required).map((row) => ({ theme, ...row })));
const total = Object.values(results).reduce((sum, rows) => sum + rows.length, 0);
for (const { theme, foreground, background, required, ratio } of failed) {
  console.error(`FAIL ${theme}: ${foreground} on ${background.replaceAll("`", "")} is ${ratio.toFixed(2)}, needs ${required}`);
}
console.log(`${total - failed.length} of ${total} contrast checks pass`);
if (failed.length) {
  console.error("Nothing was written.");
  process.exit(1);
}
writeFileSync(STYLESHEET, css);
writeFileSync(REPORT, report(themes, results));
