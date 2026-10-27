// The documentation's page tree: the MDX guides of each language, and the
// API reference under api/ in every language (it is written in English).
import { loader, type Source } from "fumadocs-core/source";
import { docs } from "./collections.ts";
import { type DocsLanguage, i18n } from "./i18n.ts";
import { openapi, operationSlug, serviceSlug } from "./openapi.ts";

// Operations sharing a name in one service (the same RPC on two paths) get
// a numbered suffix.
const taken = new Set<string>();
function uniqueSlug(item: { path?: string; method: string }): string {
  const base = operationSlug(item);
  let name = base;
  for (let i = 2; taken.has(`${serviceSlug(item)}/${name}`); i++) name = `${base}-${i}`;
  taken.add(`${serviceSlug(item)}/${name}`);
  return name;
}

const reference = await openapi.staticSource({
  baseDir: "api",
  per: "operation",
  groupBy: (entry) => serviceSlug(entry.item),
  name: (entry) => uniqueSlug(entry.item),
  meta: true,
});

// The reference's folder, its services in alphabetical order rather than
// the document's.
const operations = reference.files.filter((f) => f.path !== "api/meta.json");
const services = [...new Set(operations.map((f) => f.path.split("/")[1]))].sort();
const referenceTitle: Record<DocsLanguage, string> = {
  en: "API reference",
  "zh-Hans": "API 参考",
  "zh-Hant": "API 參考",
};

// The reference in every language, the same pages under each.
const everyLanguage = {
  ...reference,
  baseDir: undefined,
  files: i18n.languages.flatMap((lang) => [
    {
      type: "meta" as const,
      path: "api/meta.json",
      locale: lang,
      data: { title: referenceTitle[lang], pages: services },
    },
    ...operations.map((f) => ({
      ...f,
      locale: lang,
      ...(f.type === "meta" ? { data: { ...f.data, title: serviceTitle(f.path) } } : {}),
    })),
  ]),
};

// The title of a service's folder, from its path: api/billable-metric/meta.json → Billable metric.
function serviceTitle(path: string): string {
  const name = path.split("/").at(-2) ?? "";
  return name.charAt(0).toUpperCase() + name.slice(1).replaceAll("-", " ");
}

export const source = loader(
  { docs: docs.toFumadocsSource() as Source, openapi: everyLanguage as Source },
  {
    baseUrl: "/docs",
    i18n,
    url: (slugs, locale) => `/docs/${locale}/${slugs.join("/")}`,
    plugins: [openapi.loaderPlugin()],
  },
);
