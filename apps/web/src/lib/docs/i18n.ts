// The languages of the documentation: the console's, each under its own
// path (/docs/en, /docs/zh-Hans, /docs/zh-Hant), from content/docs/<lang>.
import { sourceLocale } from "@tanvo/design/strings";
import { defineI18n } from "fumadocs-core/i18n";

export const i18n = defineI18n({
  defaultLanguage: sourceLocale,
  languages: ["en", "zh-Hans", "zh-Hant"],
  parser: "dir",
  hideLocale: "never",
});

/** A language of the documentation. */
export type DocsLanguage = (typeof i18n.languages)[number];

/** Whether lang is a language of the documentation. */
export function isDocsLanguage(lang: string): lang is DocsLanguage {
  return (i18n.languages as readonly string[]).includes(lang);
}
