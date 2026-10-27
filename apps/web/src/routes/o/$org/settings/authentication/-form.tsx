// The SSO connection form of the creation and edit pages: the provider, the
// domains routed to it, the OAuth client, and the provider's settings.
import { isFieldSet, type MessageInitShape } from "@bufbuild/protobuf";
import { useStore } from "@tanstack/react-form";
import {
  type SsoConnection,
  SsoConnectionSchema,
  SsoProvider,
  TokenEndpointAuthMethod,
} from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { CopyValue } from "@tanvo/ui/copy";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { callbackPaths } from "~/components/oidc.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { changedPaths, str } from "../-lib.ts";
import { useRoles } from "../team/-roles.tsx";

/** The provider of the form, by name. */
export type ProviderName = "okta" | "entra" | "oidc";

export const providerOf: Record<ProviderName, SsoProvider> = {
  okta: SsoProvider.OKTA,
  entra: SsoProvider.ENTRA_ID,
  oidc: SsoProvider.OIDC,
};

/** The suffix of a provider's strings. */
export const providerKey = { okta: "Okta", entra: "Entra", oidc: "Oidc" } as const;

/** The name of a provider. */
export function providerName(p: SsoProvider): ProviderName {
  return p === SsoProvider.OKTA ? "okta" : p === SsoProvider.ENTRA_ID ? "entra" : "oidc";
}

/** The values of the SSO connection form. */
export type SsoValues = {
  provider: ProviderName;
  domain: string;
  additionalDomains: string;
  clientId: string;
  clientSecret: string;
  organizationName: string;
  tenantId: string;
  issuerUrl: string;
  host: string;
  defaultRoleCode: string;
  tokenEndpointAuthMethod: "basic" | "post";
  scopes: string;
  emailClaim: string;
  nameClaim: string;
  requireVerifiedEmail: boolean;
  authorizationParams: string;
};

const list = (s: string) =>
  s
    .split(/[\s,]+/)
    .map((x) => x.trim())
    .filter(Boolean);

/** The form values of a connection, or of a new one. */
export function ssoValues(c?: SsoConnection): SsoValues {
  return {
    provider: c ? providerName(c.provider) : "okta",
    domain: c?.domain ?? "",
    additionalDomains: c?.additionalDomains.join(", ") ?? "",
    clientId: c?.clientId ?? "",
    clientSecret: "",
    organizationName: c?.organizationName ?? "",
    tenantId: c?.tenantId ?? "",
    issuerUrl: c?.issuerUrl ?? "",
    host: c?.host ?? "",
    defaultRoleCode: c?.defaultRoleCode ?? "",
    tokenEndpointAuthMethod:
      c?.tokenEndpointAuthMethod === TokenEndpointAuthMethod.CLIENT_SECRET_POST ? "post" : "basic",
    scopes: c?.scopes.join(" ") ?? "",
    emailClaim: c?.emailClaim ?? "",
    nameClaim: c?.nameClaim ?? "",
    requireVerifiedEmail:
      c && isFieldSet(c, SsoConnectionSchema.field.requireVerifiedEmail) ? c.requireVerifiedEmail : true,
    authorizationParams: Object.entries(c?.authorizationParams ?? {})
      .map(([k, v]) => `${k}=${v}`)
      .join("\n"),
  };
}

const fields = {
  domain: "domain",
  additionalDomains: "additional_domains",
  clientId: "client_id",
  clientSecret: "client_secret",
  organizationName: "organization_name",
  tenantId: "tenant_id",
  issuerUrl: "issuer_url",
  host: "host",
  defaultRoleCode: "default_role_code",
  tokenEndpointAuthMethod: "token_endpoint_auth_method",
  scopes: "scopes",
  emailClaim: "email_claim",
  nameClaim: "name_claim",
  requireVerifiedEmail: "require_verified_email",
  authorizationParams: "authorization_params",
} as const;

/** The update mask of the values that changed; fields of another provider are left out. */
export function ssoChanges(initial: SsoValues, v: SsoValues): string[] {
  const own = new Set(providerFields[v.provider]);
  return changedPaths(initial, v, fields).filter((p) => own.has(p));
}

const common = ["domain", "client_id", "client_secret", "default_role_code"];
const providerFields: Record<ProviderName, string[]> = {
  okta: [...common, "organization_name", "host"],
  entra: [...common, "additional_domains", "tenant_id", "host"],
  oidc: [
    ...common,
    "additional_domains",
    "issuer_url",
    "token_endpoint_auth_method",
    "scopes",
    "email_claim",
    "name_claim",
    "require_verified_email",
    "authorization_params",
  ],
};

/** The connection of the values; fields of another provider are left unset. */
export function ssoOf(v: SsoValues, id?: string): Omit<MessageInitShape<typeof SsoConnectionSchema>, "$typeName"> {
  const p = v.provider;
  return {
    id,
    provider: id ? undefined : providerOf[p],
    domain: str(v.domain),
    clientId: str(v.clientId),
    clientSecret: str(v.clientSecret),
    defaultRoleCode: str(v.defaultRoleCode),
    host: p !== "oidc" ? str(v.host) : undefined,
    organizationName: p === "okta" ? str(v.organizationName) : undefined,
    tenantId: p === "entra" ? str(v.tenantId) : undefined,
    additionalDomains: p !== "okta" ? list(v.additionalDomains) : [],
    issuerUrl: p === "oidc" ? str(v.issuerUrl) : undefined,
    tokenEndpointAuthMethod:
      p === "oidc"
        ? v.tokenEndpointAuthMethod === "post"
          ? TokenEndpointAuthMethod.CLIENT_SECRET_POST
          : TokenEndpointAuthMethod.CLIENT_SECRET_BASIC
        : undefined,
    scopes: p === "oidc" ? list(v.scopes) : [],
    emailClaim: p === "oidc" ? str(v.emailClaim) : undefined,
    nameClaim: p === "oidc" ? str(v.nameClaim) : undefined,
    requireVerifiedEmail: p === "oidc" ? v.requireVerifiedEmail : undefined,
    authorizationParams:
      p === "oidc"
        ? Object.fromEntries(
            v.authorizationParams
              .split("\n")
              .map((l) => l.trim())
              .filter(Boolean)
              .map((l) => {
                const i = l.indexOf("=");
                return i < 0 ? [l, ""] : [l.slice(0, i).trim(), l.slice(i + 1).trim()];
              }),
          )
        : {},
  };
}

/** A form over the connection values. */
export function useSsoForm(defaultValues: SsoValues, onSubmit: (v: SsoValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

const hostname = /^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}$/i;

/** The sections of the connection form. */
export const SsoFields = withForm({
  defaultValues: ssoValues(),
  props: { editing: false },
  render: function Render({ form, editing }) {
    const t = useT();
    const { roles } = useRoles();
    const provider = useStore(form.store, (s) => s.values.provider);
    const required = { onBlur: z.string().trim().min(1, t("common.required")) };
    const redirect = typeof location === "undefined" ? callbackPaths.sso : location.origin + callbackPaths.sso;
    return (
      <>
        <FormSection title={t("team.ssoProvider")} description={t("team.ssoProviderHint")}>
          <form.AppField name="provider">
            {(f) => (
              <f.RadioField
                cards
                options={(["okta", "entra", "oidc"] as const).map((p) => ({
                  value: p,
                  label: t(`team.provider${providerKey[p]}`),
                  description: t(`team.provider${providerKey[p]}Hint`),
                  disabled: editing,
                }))}
              />
            )}
          </form.AppField>
          <Field label={t("team.redirectUri")} description={t("team.redirectUriHint")}>
            <CopyValue value={redirect} />
          </Field>
        </FormSection>

        <FormSection title={t("team.ssoDomains")} description={t("team.ssoDomainsHint")}>
          <form.AppField
            name="domain"
            validators={{ onBlur: z.string().trim().regex(hostname, t("team.domainInvalid")) }}
          >
            {(f) => <f.TextField label={t("team.domain")} placeholder="example.com" mono />}
          </form.AppField>
          {provider !== "okta" && (
            <form.AppField
              name="additionalDomains"
              validators={{
                onBlur: z.string().refine((s) => list(s).every((d) => hostname.test(d)), t("team.domainInvalid")),
              }}
            >
              {(f) => (
                <f.TextField
                  label={t("team.additionalDomains")}
                  description={t("team.additionalDomainsHint")}
                  mono
                  optional
                />
              )}
            </form.AppField>
          )}
          <form.AppField name="defaultRoleCode" validators={required}>
            {(f) => (
              <f.SelectField
                label={t("team.defaultRole")}
                description={t("team.defaultRoleHint")}
                options={roles.map((r) => ({ value: r.code, label: r.name }))}
              />
            )}
          </form.AppField>
        </FormSection>

        <FormSection title={t("team.ssoClient")} description={t(`team.provider${providerKey[provider]}Client`)}>
          {provider === "okta" && (
            <FieldRow>
              <form.AppField name="organizationName" validators={required}>
                {(f) => (
                  <f.TextField label={t("team.oktaOrganization")} description={t("team.oktaOrganizationHint")} mono />
                )}
              </form.AppField>
              <form.AppField name="host">
                {(f) => <f.TextField label={t("team.host")} description={t("team.oktaHostHint")} mono optional />}
              </form.AppField>
            </FieldRow>
          )}
          {provider === "entra" && (
            <FieldRow>
              <form.AppField name="tenantId" validators={required}>
                {(f) => <f.TextField label={t("team.tenantId")} mono />}
              </form.AppField>
              <form.AppField name="host">
                {(f) => <f.TextField label={t("team.host")} description={t("team.entraHostHint")} mono optional />}
              </form.AppField>
            </FieldRow>
          )}
          {provider === "oidc" && (
            <form.AppField
              name="issuerUrl"
              validators={{ onBlur: z.url({ protocol: /^https$/, error: t("team.issuerInvalid") }) }}
            >
              {(f) => (
                <f.TextField
                  label={t("team.issuerUrl")}
                  description={t("team.issuerUrlHint")}
                  placeholder="https://id.example.com"
                  mono
                />
              )}
            </form.AppField>
          )}
          <FieldRow>
            <form.AppField name="clientId" validators={required}>
              {(f) => <f.TextField label={t("team.clientId")} mono />}
            </form.AppField>
            <form.AppField name="clientSecret" validators={editing ? undefined : required}>
              {(f) => (
                <f.TextField
                  label={t("team.clientSecret")}
                  description={editing ? t("team.clientSecretKeep") : undefined}
                  type="password"
                  autoComplete="off"
                  mono
                  optional={editing}
                />
              )}
            </form.AppField>
          </FieldRow>
        </FormSection>

        {provider === "oidc" && (
          <FormSection title={t("team.ssoAdvanced")} description={t("team.ssoAdvancedHint")}>
            <form.AppField name="tokenEndpointAuthMethod">
              {(f) => (
                <f.SelectField
                  label={t("team.tokenAuth")}
                  options={[
                    { value: "basic", label: "client_secret_basic" },
                    { value: "post", label: "client_secret_post" },
                  ]}
                />
              )}
            </form.AppField>
            <form.AppField name="scopes">
              {(f) => (
                <f.TextField
                  label={t("team.scopes")}
                  description={t("team.scopesHint")}
                  placeholder="openid email profile"
                  mono
                  optional
                />
              )}
            </form.AppField>
            <FieldRow>
              <form.AppField name="emailClaim">
                {(f) => <f.TextField label={t("team.emailClaim")} placeholder="email" mono optional />}
              </form.AppField>
              <form.AppField name="nameClaim">
                {(f) => <f.TextField label={t("team.nameClaim")} placeholder="name" mono optional />}
              </form.AppField>
            </FieldRow>
            <form.AppField name="requireVerifiedEmail">
              {(f) => <f.SwitchField label={t("team.requireVerified")} description={t("team.requireVerifiedHint")} />}
            </form.AppField>
            <form.AppField name="authorizationParams">
              {(f) => (
                <f.TextareaField
                  label={t("team.authParams")}
                  description={t("team.authParamsHint")}
                  rows={3}
                  optional
                />
              )}
            </form.AppField>
          </FormSection>
        )}
      </>
    );
  },
});
