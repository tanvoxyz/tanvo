import { createFileRoute } from "@tanstack/react-router";
import type { Address } from "@tanvo/proto/tanvo/common/v1/types_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section } from "@tanvo/ui/card";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { countryName } from "~/lib/options.ts";
import { dateOf } from "~/lib/proto.ts";
import { useEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId/")({
  component: EntityOverview,
});

function AddressBlock({ a }: { a: Address | undefined }) {
  const { locale } = useI18n();
  if (!a || !(a.line1 || a.city || a.country)) return <span className="text-fg-subtle">—</span>;
  return (
    <address className="not-italic">
      {[a.line1, a.line2, [a.zipcode, a.city].filter(Boolean).join(" "), a.state, countryName(locale, a.country)]
        .filter(Boolean)
        .map((l) => (
          <div key={l}>{l}</div>
        ))}
    </address>
  );
}

function EntityOverview() {
  const t = useT();
  const f = useFormat();
  const e = useEntity();
  const onOff = (on: boolean) =>
    on ? (
      <Badge tone="success" dot>
        {t("settings.enabled")}
      </Badge>
    ) : (
      <Badge dot>{t("settings.disabled")}</Badge>
    );
  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("settings.sectionLegal")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("common.name"), value: e.name },
                { label: t("common.code"), value: <span className="font-mono">{e.code}</span> },
                { label: t("settings.legalName"), value: e.legalName || undefined },
                { label: t("settings.legalNumber"), value: e.legalNumber || undefined },
                { label: t("settings.taxId"), value: e.taxIdentificationNumber || undefined },
                { label: t("settings.contactEmail"), value: e.email || undefined },
                { label: t("settings.phone"), value: e.phone || undefined },
                { label: t("settings.address"), value: <AddressBlock a={e.address} /> },
              ]}
            />
          </Card>
        </Section>
        <Section title={t("settings.sectionCompliance")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("settings.euTax"), value: onOff(e.euTaxManagement) },
                { label: t("settings.einvoicing"), value: onOff(e.einvoicing) },
              ]}
            />
          </Card>
        </Section>
      </div>
      <div className="flex flex-col gap-6">
        <Section title={t("settings.sectionDefaults")}>
          <Card>
            <DescriptionList
              items={[
                {
                  label: t("settings.defaultCurrency"),
                  value: e.defaultCurrency && `${e.defaultCurrency} · ${f.displayName("currency", e.defaultCurrency)}`,
                },
                { label: t("common.timezone"), value: e.timezone || undefined },
                {
                  label: t("settings.documentLocale"),
                  value: e.documentLocale ? f.displayName("language", e.documentLocale) : undefined,
                },
                { label: t("settings.netPaymentTerm"), value: t("common.days", { count: e.netPaymentTermDays }) },
                { label: t("settings.gracePeriod"), value: t("common.days", { count: e.invoiceGracePeriodDays }) },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(e.createdAt)} time /> },
                e.archivedAt && {
                  label: t("settings.archivedAt"),
                  value: <DateTime value={dateOf(e.archivedAt)} time />,
                },
              ]}
            />
          </Card>
        </Section>
      </div>
    </div>
  );
}
