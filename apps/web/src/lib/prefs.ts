// The preferences of the console's user: locale, theme and density. They
// live in cookies, so that the server renders the page in them; the
// locale defaults to the browser's languages.

import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequest } from "@tanstack/react-start/server";
import { type Locale, locales, sourceLocale } from "@tanvo/design/strings";

export type Theme = "system" | "light" | "dark";
export type Density = "comfortable" | "compact";

/** The preferences of the user. */
export type Prefs = { locale: Locale; theme: Theme; density: Density };

export const localeCookie = "tanvo_locale";
export const themeCookie = "tanvo_theme";
export const densityCookie = "tanvo_density";

function cookie(header: string | null | undefined, name: string): string | undefined {
  for (const part of (header ?? "").split(";")) {
    const i = part.indexOf("=");
    if (i > 0 && part.slice(0, i).trim() === name) return decodeURIComponent(part.slice(i + 1).trim());
  }
  return undefined;
}

/** The locale of the strings for a BCP 47 language tag, if any. */
export function matchLocale(tag: string): Locale | undefined {
  const t = tag.trim().toLowerCase();
  if (!t) return undefined;
  const exact = locales.find((l) => l.toLowerCase() === t);
  if (exact) return exact;
  if (t.startsWith("zh")) {
    return /-(hant|tw|hk|mo)\b/.test(t) ? "zh-Hant" : "zh-Hans";
  }
  return locales.find((l) => l.split("-")[0].toLowerCase() === t.split("-")[0]);
}

/** The best locale for an Accept-Language header or a list of languages. */
export function negotiate(languages: readonly string[]): Locale {
  for (const lang of languages) {
    const m = matchLocale(lang);
    if (m) return m;
  }
  return sourceLocale;
}

function parseAcceptLanguage(header: string | null): string[] {
  return (header ?? "")
    .split(",")
    .map((part) => {
      const [tag, ...params] = part.trim().split(";");
      const q = params.map((p) => p.trim()).find((p) => p.startsWith("q="));
      return { tag, q: q ? Number(q.slice(2)) : 1 };
    })
    .filter((x) => x.tag && x.q > 0)
    .sort((a, b) => b.q - a.q)
    .map((x) => x.tag);
}

function fromCookies(header: string | null | undefined, languages: () => string[]): Prefs {
  const locale = matchLocale(cookie(header, localeCookie) ?? "") ?? negotiate(languages());
  const theme = cookie(header, themeCookie);
  const density = cookie(header, densityCookie);
  return {
    locale,
    theme: theme === "light" || theme === "dark" ? theme : "system",
    density: density === "compact" ? "compact" : "comfortable",
  };
}

/** The preferences of the request being rendered, or of the browser. */
export const readPrefs = createIsomorphicFn()
  .server((): Prefs => {
    const request = getRequest();
    return fromCookies(request.headers.get("cookie"), () =>
      parseAcceptLanguage(request.headers.get("accept-language")),
    );
  })
  .client((): Prefs => fromCookies(document.cookie, () => [...navigator.languages]));

/** Saves a preference in its cookie, for a year. */
export function savePref(name: string, value: string) {
  const secure = location.protocol === "https:" ? "; Secure" : "";
  // biome-ignore lint/suspicious/noDocumentCookie: the preferences are plain cookies the server reads.
  document.cookie = `${name}=${encodeURIComponent(value)}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`;
}
