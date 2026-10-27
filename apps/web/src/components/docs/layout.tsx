// The frame of the documentation: Fumadocs' provider and layout in the
// language of the URL, on the console's theme.
import { zhCN } from "@fumadocs/language/zh-cn";
import { zhTW } from "@fumadocs/language/zh-tw";

import { openapiTranslations } from "fumadocs-openapi/i18n";
import { i18nProvider, uiTranslations } from "fumadocs-ui/i18n";
import { DocsLayout } from "fumadocs-ui/layouts/docs";
import { RootProvider } from "fumadocs-ui/provider/tanstack";
import type { ComponentProps, ReactNode } from "react";
import { Logo } from "~/components/brand.tsx";
import { type DocsLanguage, i18n } from "~/lib/docs/i18n.ts";

const translations = i18n
  .translations()
  .extend(uiTranslations())
  .extend(openapiTranslations())
  .preset("zh-Hans", zhCN())
  .preset("zh-Hant", zhTW());

/** The documentation's page with its sidebar of tree. */
export function DocsFrame({
  lang,
  tree,
  children,
}: {
  lang: DocsLanguage;
  tree: ComponentProps<typeof DocsLayout>["tree"];
  children: ReactNode;
}) {
  return (
    <RootProvider i18n={i18nProvider(translations, lang)} theme={{ enabled: false }}>
      <DocsLayout
        tree={tree}
        i18n
        themeSwitch={{ enabled: false }}
        nav={{ title: <Logo />, url: `/docs/${lang}` }}
        links={[{ text: consoleLabel[lang], url: "/" }]}
      >
        {children}
      </DocsLayout>
    </RootProvider>
  );
}

const consoleLabel: Record<DocsLanguage, string> = { en: "Console", "zh-Hans": "控制台", "zh-Hant": "控制台" };
