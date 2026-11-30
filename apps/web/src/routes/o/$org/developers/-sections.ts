// The sections of the developers area.
import { useT } from "@tanvo/ui/i18n";
import type { SectionGroup } from "../settings/-layout.tsx";

/** The sections of the developers area, in order; the first one permitted is its home. */
export function useDeveloperSections(): SectionGroup[] {
  const t = useT();
  return [
    {
      label: t("developers.groupAccess"),
      items: [
        {
          to: "/o/$org/developers/api-keys",
          label: t("developers.apiKeys"),
          icon: "apiKeys",
          permission: "developers:keys:manage",
        },
        {
          to: "/o/$org/developers/mcp-tokens",
          label: t("developers.mcpTokens"),
          icon: "sparkle",
          permission: "ai_conversations:create",
        },
        {
          to: "/o/$org/developers/webhooks",
          label: t("developers.webhooks"),
          icon: "webhooks",
          permission: "developers:manage",
        },
      ],
    },
    {
      label: t("developers.groupActivity"),
      items: [
        { to: "/o/$org/developers/events", label: t("developers.events"), icon: "events", permission: "events:read" },
        {
          to: "/o/$org/developers/activity-logs",
          label: t("developers.activityLogs"),
          icon: "logs",
          permission: "audit_logs:read",
        },
        {
          to: "/o/$org/developers/api-logs",
          label: t("developers.apiLogs"),
          icon: "terminal",
          permission: "audit_logs:read",
        },
      ],
    },
  ];
}
