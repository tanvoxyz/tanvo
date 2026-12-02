import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { OrderType, QuoteService, QuoteVersionStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { Combobox } from "@tanvo/ui/combobox";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useI18n, useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { type FieldViolation, fieldViolations } from "~/lib/errors.ts";
import { ensure } from "~/lib/loader.ts";
import { currencyItems } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { errorMessage } from "~/lib/query.ts";
import { CustomerName } from "../invoices/-lib.tsx";
import { ItemsEditor } from "./-billing.tsx";
import { ContentEditor } from "./-content.tsx";
import { ApproveDialog } from "./-dialogs.tsx";
import { type Items, itemsOf, jsonOf } from "./-items.ts";
import { orderTypeKey } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/$quoteId_/versions/$versionId_/edit")({
  staticData: { focus: true },
  loader: ({ context, params }) =>
    Promise.all([
      ensure(context.queryClient, params.org, QuoteService.method.getQuote, { quoteId: params.quoteId }),
      ensure(context.queryClient, params.org, QuoteService.method.getQuoteVersion, {
        quoteId: params.quoteId,
        versionId: params.versionId,
      }),
    ]),
  component: EditVersion,
});

const NO_ENTITY = "default";

function EditVersion() {
  const t = useT();
  const { locale, messages } = useI18n();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { quoteId, versionId } = Route.useParams();
  const quote = useSuspenseQuery(QuoteService.method.getQuote, { quoteId }).data.quote!;
  const version = useSuspenseQuery(QuoteService.method.getQuoteVersion, { quoteId, versionId }).data.version!;
  const entities = useQuery(
    BillingEntityService.method.listBillingEntities,
    { pageSize: 100 },
    { enabled: org.can("billing_entities:read") },
  );
  const [content, setContent] = useState(version.content);
  const [currency, setCurrency] = useState(version.currency);
  const [entity, setEntity] = useState(version.billingEntityId || NO_ENTITY);
  const [items, setItems] = useState<Items>(() => itemsOf(version.billingItems));
  const [violations, setViolations] = useState<FieldViolation[]>([]);
  const [approving, setApproving] = useState(false);
  const [pending, setPending] = useState<"save" | "approve" | null>(null);
  const update = useMutation(QuoteService.method.updateQuoteVersion, { meta: { silent: true } });
  const amending = quote.orderType === OrderType.SUBSCRIPTION_AMENDMENT;
  const draft = version.status === QuoteVersionStatus.DRAFT;
  const params = { org: org.id, quoteId };

  const save = async (): Promise<boolean> => {
    setViolations([]);
    try {
      await update.mutateAsync({
        quoteId,
        version: {
          id: versionId,
          content,
          currency: currency || undefined,
          billingEntityId: entity === NO_ENTITY ? undefined : entity,
          billingItems: jsonOf(items, quote.orderType),
        },
        updateMask: { paths: ["content", "currency", "billing_entity_id", "billing_items"] },
      });
    } catch (err) {
      const v = fieldViolations(err);
      setViolations(v);
      toast(v.length ? t("quotes.saveInvalid") : errorMessage(err), { type: "error" });
      return false;
    }
    await queryClient.invalidateQueries();
    return true;
  };
  const back = () => navigate({ to: "/o/$org/quotes/$quoteId", params });
  const reason = (v: FieldViolation) => {
    const key = `errors.${v.reason.replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase())}` as MessageKey;
    return key in messages ? t(key) : v.description || v.reason;
  };

  const entityOptions = [
    { value: NO_ENTITY, label: t("quotes.customerDefault") },
    ...(entities.data?.billingEntities ?? [])
      .filter((e) => !e.archivedAt || e.id === version.billingEntityId)
      .map((e) => ({ value: e.id, label: e.name, hint: e.code })),
  ];
  const currencies = currencyItems(locale);

  return (
    <FormPage
      onCancel={back}
      // Saved before approving: the approval leaves the page.
      values={approving ? undefined : [content, currency, entity, items]}
      title={t("quotes.editTitle", { number: quote.number, version: version.version })}
      description={<CustomerName id={quote.customerId} />}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/quotes" params={{ org: org.id }}>
              {t("quotes.title")}
            </Link>,
            <Link key="quote" to="/o/$org/quotes/$quoteId" params={params}>
              {quote.number}
            </Link>,
            `v${version.version}`,
          ]}
        />
      }
      onSubmit={async () => {
        setPending("save");
        const ok = await save();
        setPending(null);
        if (ok) {
          toast(t("common.saved"), { type: "success" });
          await navigate({ to: "/o/$org/quotes/$quoteId/versions/$versionId", params: { ...params, versionId } });
        }
      }}
      actions={
        <>
          {draft && org.can("quotes:approve") && (
            <Button
              variant="secondary"
              icon="check"
              loading={pending === "approve"}
              onClick={async () => {
                setPending("approve");
                const ok = await save();
                setPending(null);
                if (ok) setApproving(true);
              }}
            >
              {t("quotes.saveAndApprove")}
            </Button>
          )}
          <Button type="submit" variant="primary" loading={pending === "save"} disabled={!draft}>
            {t("quotes.saveDraft")}
          </Button>
        </>
      }
    >
      {!draft && <Callout tone="warning">{t("quotes.notDraft")}</Callout>}
      {violations.length > 0 && (
        <Callout tone="danger" title={t("quotes.violationsTitle")}>
          <ul className="list-disc pl-5">
            {violations.map((v) => (
              <li key={`${v.field}:${v.reason}`}>
                <span className="font-mono text-caption">{v.field.replace(/^version\./, "")}</span>: {reason(v)}
              </li>
            ))}
          </ul>
        </Callout>
      )}
      <FormSection title={t("quotes.settings")} description={t("quotes.settingsHint")}>
        <Field label={t("quotes.orderType")}>
          <span className="text-body text-fg">{t(orderTypeKey(quote.orderType))}</span>
        </Field>
        <FieldRow>
          <Field
            label={t("common.currency")}
            description={amending ? t("quotes.currencyLocked") : t("quotes.currencyHint")}
          >
            <Combobox
              aria-label={t("common.currency")}
              items={currencies}
              value={
                currency ? (currencies.find((c) => c.value === currency) ?? { value: currency, label: currency }) : null
              }
              onValueChange={(i) => setCurrency(i?.value ?? "")}
              placeholder={t("common.select")}
              disabled={amending}
            />
          </Field>
          <Field label={t("quotes.billingEntity")} description={t("quotes.billingEntityHint")}>
            <Select
              aria-label={t("quotes.billingEntity")}
              options={entityOptions}
              value={entity}
              onValueChange={setEntity}
              disabled={!org.can("billing_entities:read")}
            />
          </Field>
        </FieldRow>
      </FormSection>
      <FormSection title={t("quotes.billingItems")} description={t("quotes.billingItemsHint")}>
        {currency ? (
          <ItemsEditor orderType={quote.orderType} currency={currency} value={items} onChange={setItems} />
        ) : (
          <Callout tone="info">{t("quotes.pickCurrencyFirst")}</Callout>
        )}
      </FormSection>
      <FormSection title={t("quotes.content")} description={t("quotes.contentSectionHint")}>
        <ContentEditor
          quoteId={quoteId}
          value={content}
          onChange={setContent}
          variables={version.mentionVariables}
          images={quote.images}
        />
      </FormSection>
      {approving && (
        <ApproveDialog
          quote={quote}
          version={version}
          open
          onOpenChange={(o) => {
            if (!o) setApproving(false);
          }}
        />
      )}
    </FormPage>
  );
}
