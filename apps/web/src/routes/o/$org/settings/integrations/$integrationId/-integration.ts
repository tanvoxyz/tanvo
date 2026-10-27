// The integration of the detail page's tabs.
import { useSuspenseQuery } from "@connectrpc/connect-query";
import { getRouteApi } from "@tanstack/react-router";
import { type Integration, IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";

const route = getRouteApi("/o/$org/settings/integrations/$integrationId");

/** The integration of the page. */
export function useIntegration(): Integration {
  const { integrationId } = route.useParams();
  const { data } = useSuspenseQuery(IntegrationService.method.getIntegration, { integrationId });
  return data.integration!;
}
