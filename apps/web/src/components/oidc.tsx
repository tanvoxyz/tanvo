// The sign-in buttons of Google and of the organizations' SSO.
import { useMutation } from "@connectrpc/connect-query";
import { AuthService, OidcIntent, OidcProvider } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";

/** The callback path of each provider, as the API server expects (AppURL + path). */
export const callbackPaths = { google: "/auth/google/callback", sso: "/auth/oidc/callback" } as const;

/** Starts an OpenID Connect sign-in and goes to the provider. */
export function useOidc() {
  const start = useMutation(AuthService.method.startOidcSignIn);
  return {
    pending: start.isPending,
    begin: async (
      provider: "google" | "sso",
      intent: OidcIntent,
      extra: { email?: string; inviteToken?: string; organizationName?: string } = {},
    ) => {
      const res = await start.mutateAsync({
        provider: provider === "google" ? OidcProvider.GOOGLE : OidcProvider.SSO,
        intent,
        redirectUri: location.origin + callbackPaths[provider],
        ...extra,
      });
      location.assign(res.authorizationUrl);
    },
  };
}

/** The Google button. */
export function GoogleButton({ intent, inviteToken }: { intent: OidcIntent; inviteToken?: string }) {
  const t = useT();
  const oidc = useOidc();
  return (
    <Button
      variant="secondary"
      size="lg"
      className="w-full"
      loading={oidc.pending}
      onClick={() => oidc.begin("google", intent, { inviteToken })}
    >
      <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden>
        <path
          fill="#EA4335"
          d="M12 10.2v3.9h5.5c-.2 1.3-1.6 3.8-5.5 3.8-3.3 0-6-2.7-6-6.1s2.7-6.1 6-6.1c1.9 0 3.1.8 3.8 1.5l2.6-2.5C16.8 3.2 14.6 2.2 12 2.2 6.6 2.2 2.2 6.6 2.2 12s4.4 9.8 9.8 9.8c5.7 0 9.4-4 9.4-9.6 0-.6-.1-1.1-.2-1.6H12z"
        />
      </svg>
      {t("auth.continueWith", { provider: "Google" })}
    </Button>
  );
}

export { OidcIntent };
