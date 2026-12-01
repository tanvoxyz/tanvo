// Writes gen/ts for the web clients: tokens.ts, tokens.css (the CSS
// variables of both themes), theme.css (the Tailwind theme over them),
// icons.ts, strings.ts (the keys and locales) and strings/<locale>.ts
// (each locale's messages, loaded apart).
import { HEADER, hex, kebab, mapValues, write } from "./util.js";

const json = (v) => JSON.stringify(v, null, 2);

function rgba({ r, g, b, a }) {
  return a === 1 ? hex({ r, g, b, a }) : `rgb(${r} ${g} ${b} / ${a})`;
}

function shadow(layers) {
  return layers.map((s) => `${s.x}px ${s.y}px ${s.blur}px ${s.spread}px ${rgba(s.color)}`).join(", ");
}

function tokensTs(t) {
  return `${HEADER("//")}
/** The semantic colors of each theme, as CSS colors. */
export const themes = ${json(mapValues(t.themes, (c) => mapValues(c, rgba)))} as const;

export type Theme = keyof typeof themes;
export type ColorName = keyof (typeof themes)['light'];

/** The palette the semantic colors reference. */
export const palette = ${json(mapValues(t.palette, (s) => mapValues(s, rgba)))} as const;

/** The type scale, in CSS px. */
export const typography = ${json(t.typography)} as const;

/** Spacing steps, in CSS px. */
export const spacing = ${json(t.spacing)} as const;

/** Corner radii, in CSS px. */
export const radius = ${json(t.radius)} as const;

/** The shadows of each theme, as CSS box-shadow values. */
export const elevation = ${json(mapValues(t.elevation, (e) => mapValues(e, shadow)))} as const;

/** Durations, in milliseconds. */
export const duration = ${json(t.duration)} as const;

/** Easing curves, as cubic Bézier control points. */
export const easing = ${json(t.easing)} as const;

/** Sizes of the layout, in CSS px. */
export const layout = ${json(t.layout)} as const;
`;
}

function vars(prefix, o, unit = "") {
  return Object.entries(o).map(([k, v]) => `  --tanvo-${prefix}-${kebab(k)}: ${v}${unit};`);
}

function themeVars(t, theme) {
  return [...vars("color", mapValues(t.themes[theme], rgba)), ...vars("elevation", mapValues(t.elevation[theme], shadow))].join(
    "\n",
  );
}

function typeVars(scale) {
  return Object.entries(scale)
    .flatMap(([k, s]) => [
      `  --tanvo-type-${kebab(k)}-size: ${s.size}px;`,
      `  --tanvo-type-${kebab(k)}-line-height: ${s.lineHeight}px;`,
      `  --tanvo-type-${kebab(k)}-weight: ${s.weight};`,
      `  --tanvo-type-${kebab(k)}-tracking: ${s.tracking}px;`,
    ])
    .join("\n");
}

function tokensCss(t) {
  const indent = (s) => s.replace(/^/gm, "  ");
  return `${HEADER("/*", " */")}
/* The light theme is the default; the dark theme follows the system unless
   data-theme on the root element picks one. */
:root {
  color-scheme: light dark;
  --tanvo-font-sans: 'Geist Variable', ui-sans-serif, system-ui, sans-serif;
  --tanvo-font-mono: 'Geist Mono Variable', ui-monospace, SFMono-Regular, monospace;
${themeVars(t, "light")}
${typeVars(t.typography)}
${vars("spacing", t.spacing, "px").join("\n")}
${vars("radius", t.radius, "px").join("\n")}
${vars("duration", t.duration, "ms").join("\n")}
${vars(
  "easing",
  mapValues(t.easing, (e) => `cubic-bezier(${e.join(", ")})`),
).join("\n")}
${vars("layout", t.layout, "px").join("\n")}
}

@media (prefers-color-scheme: dark) {
  :root:not([data-theme='light']) {
    color-scheme: dark;
${indent(indent(themeVars(t, "dark").replace(/^ {2}/gm, "")))}
  }
}

:root[data-theme='light'] {
  color-scheme: light;
}

:root[data-theme='dark'] {
  color-scheme: dark;
${themeVars(t, "dark")}
}
`;
}

// The Tailwind v4 theme: the default palette is cleared, so that utilities
// name only semantic colors (bg-surface, text-fg-muted, border-border…).
function themeCss(t) {
  const colors = Object.keys(t.themes.light).map((k) => `  --color-${kebab(k)}: var(--tanvo-color-${kebab(k)});`);
  const text = Object.keys(t.typography).flatMap((k) => [
    `  --text-${kebab(k)}: var(--tanvo-type-${kebab(k)}-size);`,
    `  --text-${kebab(k)}--line-height: var(--tanvo-type-${kebab(k)}-line-height);`,
    `  --text-${kebab(k)}--font-weight: var(--tanvo-type-${kebab(k)}-weight);`,
    `  --text-${kebab(k)}--letter-spacing: var(--tanvo-type-${kebab(k)}-tracking);`,
  ]);
  const radii = Object.keys(t.radius).map((k) => `  --radius-${kebab(k)}: var(--tanvo-radius-${kebab(k)});`);
  const shadows = Object.keys(t.elevation.light).map((k) => `  --shadow-${kebab(k)}: var(--tanvo-elevation-${kebab(k)});`);
  const eases = Object.keys(t.easing).map((k) => `  --ease-${kebab(k)}: var(--tanvo-easing-${kebab(k)});`);
  const sizes = Object.keys(t.layout).map((k) => `  --spacing-${kebab(k)}: var(--tanvo-layout-${kebab(k)});`);
  return `${HEADER("/*", " */")}
/* Import after tailwindcss and tokens.css. */
@theme inline {
  --color-*: initial;
  --color-transparent: transparent;
  --color-current: currentColor;
  --color-white: #FFFFFF;
  --color-black: #000000;
${colors.join("\n")}
  --font-sans: var(--tanvo-font-sans);
  --font-mono: var(--tanvo-font-mono);
${text.join("\n")}
${radii.join("\n")}
${shadows.join("\n")}
${eases.join("\n")}
${sizes.join("\n")}
}
`;
}

function iconsTs(icons) {
  return `${HEADER("//")}
/** The side of the square view box of every icon's paths. */
export const iconViewBox = 256;

/** The path data of each icon, in its Regular and Fill weights. */
export const icons = ${json(icons)} as const;

export type IconName = keyof typeof icons;
export type IconWeight = 'regular' | 'fill';
`;
}

function stringsTs(s) {
  const keys = s.entries.map((e) => e.key);
  return `${HEADER("//")}
/** The locale the strings are written in, and the fallback of the others. */
export const sourceLocale = 'en';

/** The locales of the strings. */
export const locales = ${json(s.locales)} as const;

export type Locale = (typeof locales)[number];

/** The keys of the strings. */
export type MessageKey =
${keys.map((k) => `  | '${k}'`).join("\n")};

/** The ICU MessageFormat strings of one locale. */
export type Messages = { readonly [K in MessageKey]: string };

/** Loads the strings of a locale. */
export const loadMessages: { readonly [L in Locale]: () => Promise<Messages> } = {
${s.locales.map((l) => `  '${l}': () => import('./strings/${l}.ts').then((m) => m.messages),`).join("\n")}
};
`;
}

function localeTs(s, locale) {
  const messages = Object.fromEntries(s.entries.map((e) => [e.key, s.messages[locale][e.key].text]));
  return `${HEADER("//")}
import type { Messages } from '../strings.ts';

/** The strings of ${locale}. */
export const messages: Messages = ${json(messages)};
`;
}

export function emitTs(tokens, icons, strings) {
  write("gen/ts/tokens.ts", tokensTs(tokens));
  write("gen/ts/tokens.css", tokensCss(tokens));
  write("gen/ts/theme.css", themeCss(tokens));
  write("gen/ts/icons.ts", iconsTs(icons));
  write("gen/ts/strings.ts", stringsTs(strings));
  for (const locale of strings.locales) write(`gen/ts/strings/${locale}.ts`, localeTs(strings, locale));
}
