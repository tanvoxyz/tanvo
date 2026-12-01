// The sections of the developers panel.
import { useT } from "@tanvo/ui/i18n";
import type { IconName } from "@tanvo/ui/icon";

/** A section of the panel: its path in the panel and the permission it needs. */
export type DevSection = { path: string; label: string; icon: IconName; permission?: string };

/** The sections of the developers panel, in order; the first one permitted is its home. */
export function useDeveloperSections(): DevSection[] {
  const t = useT();
  return [
    { path: "/api-keys", label: t("developers.apiKeys"), icon: "apiKeys", permission: "developers:keys:manage" },
    { path: "/mcp-tokens", label: t("developers.mcpTokens"), icon: "sparkle", permission: "ai_conversations:create" },
    { path: "/webhooks", label: t("developers.webhooks"), icon: "webhooks", permission: "developers:manage" },
    { path: "/events", label: t("developers.events"), icon: "events", permission: "events:read" },
    { path: "/activity-logs", label: t("developers.activityLogs"), icon: "logs", permission: "audit_logs:read" },
    { path: "/api-logs", label: t("developers.apiLogs"), icon: "terminal", permission: "audit_logs:read" },
  ];
}
