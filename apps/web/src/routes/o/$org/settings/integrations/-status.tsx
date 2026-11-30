// The badge of an integration's connection status.
import type { IntegrationConnectionStatus } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { Badge } from "@tanvo/ui/badge";
import { useT } from "@tanvo/ui/i18n";
import { connectionStatusBadge } from "./-providers.ts";

/** The connection status as a badge; nothing when unknown. */
export function ConnectionBadge({ status }: { status: IntegrationConnectionStatus }) {
  const t = useT();
  const b = connectionStatusBadge(status);
  return b ? (
    <Badge tone={b.tone} dot>
      {t(b.label)}
    </Badge>
  ) : null;
}
