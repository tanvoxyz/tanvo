import { createFileRoute } from "@tanstack/react-router";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { PaymentTable } from "../../payments/-lib.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/payments")({
  component: CustomerPayments,
});

function CustomerPayments() {
  const t = useT();
  const org = useOrg();
  const { customerId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <Section
        title={t("payments.title")}
        actions={
          org.can("payments:create") && (
            <ButtonLink size="sm" icon="add" to="/o/$org/payments/new" params={{ org: org.id }}>
              {t("payments.new")}
            </ButtonLink>
          )
        }
      >
        <PaymentTable
          label={t("payments.title")}
          customerId={customerId}
          hideCustomer
          empty={<EmptyState icon="payments" title={t("payments.emptyTitle")} description={t("payments.emptyHint")} />}
        />
      </Section>
    </div>
  );
}
