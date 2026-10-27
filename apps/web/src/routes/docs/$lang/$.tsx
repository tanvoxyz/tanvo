// A page of the documentation: an MDX guide or an operation of the API
// reference, in the language of the URL.
import { createFileRoute, notFound } from "@tanstack/react-router";
import { createServerFn } from "@tanstack/react-start";
import { useFumadocsLoader } from "fumadocs-core/source/client";
import type { OpenAPIPageData } from "fumadocs-openapi/server";
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from "fumadocs-ui/layouts/docs/page";
import { Suspense, use } from "react";
import { z } from "zod";
import { ApiPage } from "~/components/docs/api-page.tsx";
import { DocsFrame } from "~/components/docs/layout.tsx";
import { mdxComponents } from "~/components/docs/mdx.tsx";
import styles from "~/docs.css?url";
import { docs } from "~/lib/docs/collections.ts";
import { type DocsLanguage, isDocsLanguage } from "~/lib/docs/i18n.ts";

const load = createServerFn({ method: "GET" })
  .validator(z.object({ lang: z.string(), slugs: z.array(z.string()) }))
  .handler(async ({ data: { lang, slugs } }) => {
    const { source } = await import("~/lib/docs/source.ts");
    const page = source.getPage(slugs, lang);
    if (!page) throw notFound();
    const tree = await source.serializePageTree(source.getPageTree(lang));
    if (page.type !== "docs") {
      const data = page.data as OpenAPIPageData;
      return {
        kind: "openapi" as const,
        title: data.title ?? "",
        description: data.description ?? "",
        props: data.getOpenAPIPageProps(),
        tree,
      };
    }
    return { kind: "guide" as const, path: page.path, title: page.data.title ?? "", tree };
  });

export const Route = createFileRoute("/docs/$lang/$")({
  beforeLoad: ({ params }) => {
    if (!isDocsLanguage(params.lang)) throw notFound();
  },
  loader: async ({ params }) => {
    const slugs = (params._splat ?? "").split("/").filter(Boolean);
    const data = await load({ data: { lang: params.lang, slugs } });
    if (data.kind === "guide") await docs.getPage(data.path)?.preload();
    return data;
  },
  head: ({ loaderData }) => ({
    meta: [{ title: loaderData?.title ? `${loaderData.title} · Tanvo` : "Tanvo" }],
    links: [{ rel: "stylesheet", href: styles }],
  }),
  component: Page,
});

function Page() {
  const { lang } = Route.useParams();
  const data = useFumadocsLoader(Route.useLoaderData());
  return (
    <DocsFrame lang={lang as DocsLanguage} tree={data.tree}>
      {data.kind === "openapi" ? (
        <DocsPage full>
          <DocsTitle>{data.title}</DocsTitle>
          <DocsDescription>{data.description}</DocsDescription>
          <DocsBody>
            <ApiPage {...data.props} />
          </DocsBody>
        </DocsPage>
      ) : (
        <Suspense>
          <Guide path={data.path} />
        </Suspense>
      )}
    </DocsFrame>
  );
}

function Guide({ path }: { path: string }) {
  const page = docs.getPage(path);
  if (!page) throw new Error(`unknown page: ${path}`);
  const { toc } = use(page.load());
  const MDX = page.body;
  return (
    <DocsPage toc={toc}>
      <DocsTitle>{page.title}</DocsTitle>
      <DocsDescription>{page.description}</DocsDescription>
      <DocsBody>
        <MDX components={mdxComponents()} />
      </DocsBody>
    </DocsPage>
  );
}
