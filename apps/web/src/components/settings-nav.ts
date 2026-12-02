// The settings area's sections: the console's sidebar shows them instead
// of the console's navigation while a settings page is open.
import { useT } from "@tanvo/ui/i18n";
import type { IconName } from "@tanvo/ui/icon";
import { useCapabilities } from "~/lib/cloud.tsx";
import { useOrg } from "~/lib/org.tsx";

/** A section of the settings: a route under /o/$org/settings and the permission it needs. */
export type SettingsSection = { to: string; label: string; icon: IconName; permission?: string };

/** The sections of the settings in labelled groups, those the member may open. */
export function useSettingsSections(): { label: string; items: SettingsSection[] }[] {
  const t = useT();
  const org = useOrg();
  const { billing } = useCapabilities();
  const groups: { label: string; items: SettingsSection[] }[] = [
    {
      label: t("settings.groupOrganization"),
      items: [
        {
          to: "/o/$org/settings/organization",
          label: t("settings.organization"),
          icon: "organization",
          permission: "organization:read",
        },
        {
          to: "/o/$org/settings/billing-entities",
          label: t("settings.billingEntities"),
          icon: "billingEntities",
          permission: "billing_entities:read",
        },
        {
          to: "/o/$org/settings/team",
          label: t("team.title"),
          icon: "team",
          permission: "organization:members:read",
        },
        {
          to: "/o/$org/settings/authentication",
          label: t("team.authentication"),
          icon: "security",
          permission: "authentication_methods:read",
        },
        {
          to: "/o/$org/settings/security-logs",
          label: t("team.securityLogs"),
          icon: "lock",
          permission: "security_logs:read",
        },
      ],
    },
    {
      label: t("settings.groupBilling"),
      items: [
        ...(billing
          ? [
              {
                to: "/o/$org/settings/plan",
                label: t("cloud.planBilling"),
                icon: "plans" as const,
                permission: "organization:update",
              },
            ]
          : []),
        {
          to: "/o/$org/settings/taxes",
          label: t("settings.taxes"),
          icon: "taxes",
          permission: "organization:taxes:read",
        },
        {
          to: "/o/$org/settings/invoices",
          label: t("settings.invoices"),
          icon: "invoices",
          permission: "invoice_custom_sections:read",
        },
        {
          to: "/o/$org/settings/dunning",
          label: t("dunning.title"),
          icon: "dunning",
          permission: "dunning_campaigns:read",
        },
        {
          to: "/o/$org/settings/attribution",
          label: t("settings.attribution"),
          icon: "tag",
          permission: "usage_attribution_types:read",
        },
      ],
    },
    {
      label: t("settings.groupConnections"),
      items: [
        {
          to: "/o/$org/settings/integrations",
          label: t("integrations.title"),
          icon: "integrations",
          permission: "organization:integrations:read",
        },
      ],
    },
  ];
  return groups
    .map((g) => ({ ...g, items: g.items.filter((i) => !i.permission || org.can(i.permission)) }))
    .filter((g) => g.items.length > 0);
}
