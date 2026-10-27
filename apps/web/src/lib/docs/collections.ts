// The MDX pages of the documentation, compiled by fumadocs-mdx. Client
// code imports them from here; the page tree is built in source.ts.
import { defineDocs } from "fumadocs-mdx/macro";

export const docs = defineDocs({
  dir: "content/docs",
  docs: { async: true },
});
