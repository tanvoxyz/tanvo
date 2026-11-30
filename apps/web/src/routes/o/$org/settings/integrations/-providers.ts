// The providers an organization connects: their family, how they connect,
// their settings fields and what their integration pages offer.
import { create } from "@bufbuild/protobuf";
import { IntegrationCategory } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import {
  CollectionMappingType,
  HubspotTargetedObject,
  type Integration,
  IntegrationConnectionStatus,
  IntegrationItemType,
  IntegrationProvider,
  IntegrationSchema,
} from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import type { MessageKey } from "@tanvo/ui/i18n";

/** A provider: the case of the integration's settings. */
export type ProviderName = Exclude<Integration["settings"]["case"], undefined>;

/** A settings field of a provider, by its message field name. */
export type SettingField = {
  key: string;
  label: MessageKey;
  hint?: MessageKey;
  /** Input only: never returned, kept when left empty on edit. */
  secret?: boolean;
  url?: boolean;
  required?: boolean;
  kind?: "text" | "switch" | "targetedObject";
};

/** A value the provider's connection returns: read only. */
export type OutputField = { key: string; label: MessageKey; secret?: boolean };

/** The sync switches of an integration. */
export type SyncKey = "syncInvoices" | "syncCreditNotes" | "syncPayments" | "syncSubscriptions";

/** A provider's metadata. */
export type ProviderInfo = {
  name: ProviderName;
  /** The brand name, not translated. */
  label: string;
  provider: IntegrationProvider;
  category: IntegrationCategory;
  description: MessageKey;
  /** Connected through the provider's consent page. */
  oauth?: boolean;
  fields: SettingField[];
  outputs: OutputField[];
  sync: SyncKey[];
  /** Item and collection mappings. */
  mappings?: boolean;
  /** Items fetched from the provider. */
  items?: boolean;
  /** Subsidiaries fetched from the provider (NetSuite). */
  subsidiaries?: boolean;
  /** The collection mapping types offered. */
  mappingTypes: CollectionMappingType[];
};

const redirect: SettingField = {
  key: "successRedirectUrl",
  label: "integrations.successRedirectUrl",
  hint: "integrations.successRedirectUrlHint",
  url: true,
};
const webhookSecret: OutputField = { key: "webhookSecret", label: "integrations.webhookSecret", secret: true };
const accounting: SyncKey[] = ["syncInvoices", "syncCreditNotes", "syncPayments"];
const M = CollectionMappingType;
const accountingTypes = [
  M.FALLBACK_ITEM,
  M.COUPON,
  M.SUBSCRIPTION_FEE,
  M.MINIMUM_COMMITMENT,
  M.TAX,
  M.PREPAID_CREDIT,
  M.CREDIT_NOTE,
];
const taxTypes = [M.FALLBACK_ITEM, M.SUBSCRIPTION_FEE, M.MINIMUM_COMMITMENT, M.PREPAID_CREDIT];

/** The providers, in catalog order. */
export const providers: readonly ProviderInfo[] = [
  {
    name: "stripe",
    label: "Stripe",
    provider: IntegrationProvider.STRIPE,
    category: IntegrationCategory.PAYMENT,
    description: "integrations.stripeHint",
    fields: [
      { key: "secretKey", label: "integrations.secretKey", secret: true, required: true },
      redirect,
      { key: "supports3ds", label: "integrations.supports3ds", hint: "integrations.supports3dsHint", kind: "switch" },
      {
        key: "requireTermsOfServiceConsent",
        label: "integrations.termsConsent",
        hint: "integrations.termsConsentHint",
        kind: "switch",
      },
    ],
    outputs: [],
    sync: [],
    mappingTypes: [],
  },
  {
    name: "adyen",
    label: "Adyen",
    provider: IntegrationProvider.ADYEN,
    category: IntegrationCategory.PAYMENT,
    description: "integrations.adyenHint",
    fields: [
      { key: "apiKey", label: "integrations.apiKey", secret: true, required: true },
      { key: "merchantAccount", label: "integrations.merchantAccount", required: true },
      { key: "livePrefix", label: "integrations.livePrefix", hint: "integrations.livePrefixHint" },
      { key: "hmacKey", label: "integrations.hmacKey", secret: true },
      redirect,
    ],
    outputs: [],
    sync: [],
    mappingTypes: [],
  },
  {
    name: "gocardless",
    label: "GoCardless",
    provider: IntegrationProvider.GOCARDLESS,
    category: IntegrationCategory.PAYMENT,
    description: "integrations.gocardlessHint",
    oauth: true,
    fields: [redirect],
    outputs: [webhookSecret],
    sync: [],
    mappingTypes: [],
  },
  {
    name: "cashfree",
    label: "Cashfree",
    provider: IntegrationProvider.CASHFREE,
    category: IntegrationCategory.PAYMENT,
    description: "integrations.cashfreeHint",
    fields: [
      { key: "clientId", label: "integrations.clientId", required: true },
      { key: "clientSecret", label: "integrations.clientSecret", secret: true, required: true },
      redirect,
    ],
    outputs: [],
    sync: [],
    mappingTypes: [],
  },
  {
    name: "moneyhash",
    label: "Moneyhash",
    provider: IntegrationProvider.MONEYHASH,
    category: IntegrationCategory.PAYMENT,
    description: "integrations.moneyhashHint",
    fields: [
      { key: "apiKey", label: "integrations.apiKey", secret: true, required: true },
      { key: "flowId", label: "integrations.flowId", hint: "integrations.flowIdHint" },
    ],
    outputs: [],
    sync: [],
    mappingTypes: [],
  },
  {
    name: "flutterwave",
    label: "Flutterwave",
    provider: IntegrationProvider.FLUTTERWAVE,
    category: IntegrationCategory.PAYMENT,
    description: "integrations.flutterwaveHint",
    fields: [{ key: "secretKey", label: "integrations.secretKey", secret: true, required: true }, redirect],
    outputs: [webhookSecret],
    sync: [],
    mappingTypes: [],
  },
  {
    name: "netsuite",
    label: "NetSuite",
    provider: IntegrationProvider.NETSUITE,
    category: IntegrationCategory.ACCOUNTING,
    description: "integrations.netsuiteHint",
    fields: [
      { key: "accountId", label: "integrations.accountId", required: true },
      { key: "clientId", label: "integrations.clientId", required: true },
      { key: "clientSecret", label: "integrations.clientSecret", secret: true, required: true },
      { key: "tokenId", label: "integrations.tokenId", required: true },
      { key: "tokenSecret", label: "integrations.tokenSecret", secret: true, required: true },
      {
        key: "scriptEndpointUrl",
        label: "integrations.scriptEndpointUrl",
        hint: "integrations.scriptEndpointUrlHint",
        url: true,
        required: true,
      },
    ],
    outputs: [],
    sync: accounting,
    mappings: true,
    items: true,
    subsidiaries: true,
    mappingTypes: [...accountingTypes, M.CURRENCIES],
  },
  {
    name: "xero",
    label: "Xero",
    provider: IntegrationProvider.XERO,
    category: IntegrationCategory.ACCOUNTING,
    description: "integrations.xeroHint",
    oauth: true,
    fields: [],
    outputs: [],
    sync: accounting,
    mappings: true,
    items: true,
    mappingTypes: [...accountingTypes, M.ACCOUNT],
  },
  {
    name: "anrok",
    label: "Anrok",
    provider: IntegrationProvider.ANROK,
    category: IntegrationCategory.TAX,
    description: "integrations.anrokHint",
    fields: [{ key: "apiKey", label: "integrations.apiKey", secret: true, required: true }],
    outputs: [{ key: "externalAccountId", label: "integrations.externalAccountId" }],
    sync: [],
    mappings: true,
    mappingTypes: taxTypes,
  },
  {
    name: "avalara",
    label: "Avalara",
    provider: IntegrationProvider.AVALARA,
    category: IntegrationCategory.TAX,
    description: "integrations.avalaraHint",
    fields: [
      { key: "accountId", label: "integrations.accountId", required: true },
      { key: "licenseKey", label: "integrations.licenseKey", secret: true, required: true },
      { key: "companyCode", label: "integrations.companyCode", required: true },
    ],
    outputs: [{ key: "companyId", label: "integrations.companyId" }],
    sync: [],
    mappings: true,
    mappingTypes: taxTypes,
  },
  {
    name: "hubspot",
    label: "HubSpot",
    provider: IntegrationProvider.HUBSPOT,
    category: IntegrationCategory.CRM,
    description: "integrations.hubspotHint",
    oauth: true,
    fields: [
      {
        key: "defaultTargetedObject",
        label: "integrations.targetedObject",
        hint: "integrations.targetedObjectHint",
        kind: "targetedObject",
        required: true,
      },
    ],
    outputs: [
      { key: "portalId", label: "integrations.portalId" },
      { key: "invoicesObjectTypeId", label: "integrations.invoicesObjectTypeId" },
      { key: "subscriptionsObjectTypeId", label: "integrations.subscriptionsObjectTypeId" },
    ],
    sync: ["syncInvoices", "syncSubscriptions"],
    mappingTypes: [],
  },
  {
    name: "salesforce",
    label: "Salesforce",
    provider: IntegrationProvider.SALESFORCE,
    category: IntegrationCategory.CRM,
    description: "integrations.salesforceHint",
    fields: [{ key: "instanceId", label: "integrations.instanceId", required: true }],
    outputs: [],
    sync: [],
    mappingTypes: [],
  },
];

/** The metadata of a provider name. */
export function providerInfo(name: string | undefined): ProviderInfo | undefined {
  return providers.find((p) => p.name === name);
}

/** The metadata of an integration's provider. */
export function infoOf(i: Integration): ProviderInfo | undefined {
  return providerInfo(i.settings.case) ?? providers.find((p) => p.provider === i.provider);
}

/** The catalog's families, in order, and their titles. */
export const categories: readonly { category: IntegrationCategory; label: MessageKey; hint: MessageKey }[] = [
  {
    category: IntegrationCategory.PAYMENT,
    label: "integrations.categoryPayment",
    hint: "integrations.categoryPaymentHint",
  },
  {
    category: IntegrationCategory.ACCOUNTING,
    label: "integrations.categoryAccounting",
    hint: "integrations.categoryAccountingHint",
  },
  { category: IntegrationCategory.TAX, label: "integrations.categoryTax", hint: "integrations.categoryTaxHint" },
  { category: IntegrationCategory.CRM, label: "integrations.categoryCrm", hint: "integrations.categoryCrmHint" },
];

/** The label of a family. */
export function categoryLabel(c: IntegrationCategory): MessageKey {
  return categories.find((x) => x.category === c)?.label ?? "integrations.title";
}

/** The badge of an integration's connection status; none when unknown. */
export function connectionStatusBadge(
  s: IntegrationConnectionStatus,
): { label: MessageKey; tone: "success" | "warning" | "danger" } | undefined {
  switch (s) {
    case IntegrationConnectionStatus.CONNECTED:
      return { label: "integrations.statusConnected", tone: "success" };
    case IntegrationConnectionStatus.AUTHORIZATION_REQUIRED:
      return { label: "integrations.statusAuthorizationRequired", tone: "warning" };
    case IntegrationConnectionStatus.MISCONFIGURED:
      return { label: "integrations.statusMisconfigured", tone: "danger" };
  }
  return undefined;
}

/** The labels of the sync switches. */
export const syncLabels: Record<SyncKey, { label: MessageKey; hint: MessageKey; path: string }> = {
  syncInvoices: { label: "integrations.syncInvoices", hint: "integrations.syncInvoicesHint", path: "sync_invoices" },
  syncCreditNotes: {
    label: "integrations.syncCreditNotes",
    hint: "integrations.syncCreditNotesHint",
    path: "sync_credit_notes",
  },
  syncPayments: { label: "integrations.syncPayments", hint: "integrations.syncPaymentsHint", path: "sync_payments" },
  syncSubscriptions: {
    label: "integrations.syncSubscriptions",
    hint: "integrations.syncSubscriptionsHint",
    path: "sync_subscriptions",
  },
};

/** The HubSpot objects customers are synced to. */
export const targetedObjects: readonly { value: string; label: MessageKey; object: HubspotTargetedObject }[] = [
  { value: "companies", label: "integrations.targetCompanies", object: HubspotTargetedObject.COMPANIES },
  { value: "contacts", label: "integrations.targetContacts", object: HubspotTargetedObject.CONTACTS },
];

/** The labels of the collection mapping types. */
export const mappingTypeLabels: Record<number, { label: MessageKey; hint: MessageKey }> = {
  [M.FALLBACK_ITEM]: { label: "integrations.mapFallback", hint: "integrations.mapFallbackHint" },
  [M.COUPON]: { label: "integrations.mapCoupon", hint: "integrations.mapCouponHint" },
  [M.SUBSCRIPTION_FEE]: { label: "integrations.mapSubscriptionFee", hint: "integrations.mapSubscriptionFeeHint" },
  [M.MINIMUM_COMMITMENT]: { label: "integrations.mapMinimum", hint: "integrations.mapMinimumHint" },
  [M.TAX]: { label: "integrations.mapTax", hint: "integrations.mapTaxHint" },
  [M.PREPAID_CREDIT]: { label: "integrations.mapPrepaid", hint: "integrations.mapPrepaidHint" },
  [M.CREDIT_NOTE]: { label: "integrations.mapCreditNote", hint: "integrations.mapCreditNoteHint" },
  [M.ACCOUNT]: { label: "integrations.mapAccount", hint: "integrations.mapAccountHint" },
  [M.CURRENCIES]: { label: "integrations.mapCurrencies", hint: "integrations.mapCurrenciesHint" },
};

/** The form values of an integration's settings, by field key; secrets are empty. */
export type SettingsValues = Record<string, string | boolean>;

/** The form values of the settings of an integration of provider p, or of a new one. */
export function settingsValues(p: ProviderInfo, i?: Integration): SettingsValues {
  const current = (i?.settings.case === p.name ? i.settings.value : undefined) as Record<string, unknown> | undefined;
  const out: SettingsValues = {};
  for (const f of p.fields) {
    const v = current?.[f.key];
    if (f.kind === "switch") out[f.key] = v === true;
    else if (f.kind === "targetedObject")
      out[f.key] = targetedObjects.find((o) => o.object === v)?.value ?? (i ? "" : "companies");
    else out[f.key] = f.secret ? "" : typeof v === "string" ? v : "";
  }
  return out;
}

const snake = (s: string) => s.replace(/[A-Z0-9]+/g, (m) => `_${m.toLowerCase()}`);

/** The mask path of a settings field: the provider's field and its own. */
export function settingsPath(p: ProviderInfo, key: string): string {
  return `${p.name}.${snake(key)}`;
}

/** The settings message of the values; secrets left empty are not sent. */
export function settingsOf(p: ProviderInfo, v: SettingsValues): Integration["settings"] {
  const value: Record<string, unknown> = {};
  for (const f of p.fields) {
    const x = v[f.key];
    if (f.kind === "switch") value[f.key] = x === true;
    else if (f.kind === "targetedObject") value[f.key] = targetedObjects.find((o) => o.value === x)?.object;
    else if (typeof x === "string" && x.trim()) value[f.key] = x.trim();
  }
  // The settings message of the case: create() fills its defaults.
  const msg = create(IntegrationSchema, { settings: { case: p.name, value } as never });
  return msg.settings;
}

/** The mask paths of the settings that changed; a secret changes when typed. */
export function settingsChanges(p: ProviderInfo, initial: SettingsValues, v: SettingsValues): string[] {
  return p.fields
    .filter((f) =>
      f.secret ? typeof v[f.key] === "string" && (v[f.key] as string).trim() !== "" : initial[f.key] !== v[f.key],
    )
    .map((f) => settingsPath(p, f.key));
}

/** The value of an output field of an integration. */
export function outputValue(i: Integration, key: string): string {
  const v = (i.settings.value as Record<string, unknown> | undefined)?.[key];
  return typeof v === "string" ? v : "";
}

/** The labels of the item types. */
export const itemTypeLabels: Record<number, MessageKey> = {
  [IntegrationItemType.STANDARD]: "integrations.itemStandard",
  [IntegrationItemType.TAX]: "integrations.itemTax",
  [IntegrationItemType.ACCOUNT]: "integrations.itemAccount",
};
