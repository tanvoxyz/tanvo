// The components of the documentation's MDX pages.
import { Step, Steps } from "fumadocs-ui/components/steps";
import { Tab, Tabs } from "fumadocs-ui/components/tabs";
import defaultMdxComponents from "fumadocs-ui/mdx";
import type { MDXComponents } from "mdx/types";

/** Fumadocs' default components, its steps and tabs, with overrides. */
export function mdxComponents(overrides?: MDXComponents): MDXComponents {
  return { ...defaultMdxComponents, Step, Steps, Tab, Tabs, ...overrides };
}
