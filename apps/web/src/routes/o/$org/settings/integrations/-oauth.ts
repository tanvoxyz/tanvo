// The OAuth connection of an integration: the consent page the browser is
// sent to, and the state kept until the provider redirects back.
import { useMutation } from "@connectrpc/connect-query";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";

const KEY = "tanvo.integrationOauth";

/** The URL the provider redirects to with the code. */
export function oauthRedirectUri(org: string): string {
  return `${window.location.origin}/o/${encodeURIComponent(org)}/settings/integrations/callback`;
}

/** Takes the integration waiting for the state the provider sent back. */
export function takeOauth(state: string): string | undefined {
  try {
    const raw = window.sessionStorage.getItem(KEY);
    window.sessionStorage.removeItem(KEY);
    const v = raw ? (JSON.parse(raw) as { state?: string; integrationId?: string }) : undefined;
    return v?.state === state ? v.integrationId : undefined;
  } catch {
    return undefined;
  }
}

/** Starts the OAuth connection of an integration: sends the browser to the provider's consent page. */
export function useStartOauth() {
  const start = useMutation(IntegrationService.method.startIntegrationOauth);
  return {
    pending: start.isPending,
    run: async (org: string, integrationId: string) => {
      const r = await start.mutateAsync({ integrationId, redirectUri: oauthRedirectUri(org) });
      try {
        window.sessionStorage.setItem(KEY, JSON.stringify({ state: r.state, integrationId }));
      } catch {
        // Without storage the callback cannot tell the integration; it shows an error.
      }
      window.location.assign(r.authorizationUrl);
    },
  };
}
