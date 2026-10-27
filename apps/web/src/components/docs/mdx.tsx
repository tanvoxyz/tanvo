// The components of the documentation's MDX pages.
import defaultMdxComponents from "fumadocs-ui/mdx";
import type { MDXComponents } from "mdx/types";

/** Fumadocs' components, with overrides. */
export function mdxComponents(overrides?: MDXComponents): MDXComponents {
  return { ...defaultMdxComponents, ...overrides };
}
