// The destinations of the console's sidebar and command palette.
import type { MessageKey } from "@tanvo/ui/i18n";
import type { IconName } from "@tanvo/ui/icon";

/** A destination under /o/$org. */
export type Destination = { to: string; label: MessageKey; icon: IconName; keywords?: string[]; permission?: string };

/** The groups of the sidebar, in order; a group without label is unnamed. */
export const navigation: { label?: MessageKey; items: Destination[] }[] = [
  {
    items: [
      { to: "/o/$org", label: "nav.home", icon: "home", keywords: ["dashboard", "overview"] },
      { to: "/o/$org/customers", label: "nav.customers", icon: "customers", permission: "customers:read" },
      {
        to: "/o/$org/subscriptions",
        label: "nav.subscriptions",
        icon: "subscriptions",
        permission: "subscriptions:read",
      },
      { to: "/o/$org/invoices", label: "nav.invoices", icon: "invoices", permission: "invoices:read" },
      { to: "/o/$org/payments", label: "nav.payments", icon: "payments", permission: "payments:read" },
      { to: "/o/$org/credit-notes", label: "nav.creditNotes", icon: "creditNotes", permission: "credit_notes:read" },
      { to: "/o/$org/quotes", label: "nav.quotes", icon: "quotes", permission: "quotes:read" },
      { to: "/o/$org/contracts", label: "nav.contracts", icon: "contracts", permission: "contracts:read" },
    ],
  },
  {
    label: "nav.catalog",
    items: [
      {
        to: "/o/$org/billable-metrics",
        label: "nav.billableMetrics",
        icon: "billableMetrics",
        permission: "billable_metrics:read",
      },
      { to: "/o/$org/plans", label: "nav.plans", icon: "plans", permission: "plans:read" },
      { to: "/o/$org/products", label: "nav.productCatalog", icon: "productCatalog", permission: "products:read" },
      { to: "/o/$org/add-ons", label: "nav.addOns", icon: "addOns", permission: "addons:read" },
      { to: "/o/$org/coupons", label: "nav.coupons", icon: "coupons", permission: "coupons:read" },
      { to: "/o/$org/features", label: "nav.features", icon: "features", permission: "features:read" },
    ],
  },
  {
    label: "nav.insights",
    items: [
      {
        to: "/o/$org/analytics",
        label: "nav.analytics",
        icon: "analytics",
        permission: "analytics:read",
        keywords: ["mrr", "revenue", "usage"],
      },
      {
        to: "/o/$org/assistant",
        label: "nav.assistant",
        icon: "sparkle",
        permission: "ai_conversations:create",
        keywords: ["ai", "chat", "ask"],
      },
    ],
  },
];

/** The destinations at the bottom of the sidebar. */
export const footerNavigation: Destination[] = [
  {
    to: "/o/$org/developers",
    label: "nav.developers",
    icon: "developers",
    keywords: ["api", "keys", "webhooks", "events", "logs"],
  },
  {
    to: "/o/$org/settings",
    label: "nav.settings",
    icon: "settings",
    keywords: ["organization", "taxes", "integrations", "members"],
  },
];
