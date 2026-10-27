import { createFileRoute } from "@tanstack/react-router";
import { CustomerPortalService } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { listSearch } from "~/components/search.tsx";
import { portalQuery } from "../-lib.tsx";
import { InfoSection, InvoicesSection, overviewQueries, UsageSection, WalletsSection } from "../-overview.tsx";

export const Route = createFileRoute("/customer-portal/$token/")({
  validateSearch: listSearch,
  // The sections show their own errors: a failed prefetch is left to them.
  loader: async ({ context: { queryClient: qc }, params: { token } }) => {
    await Promise.all([
      qc.prefetchQuery(portalQuery(token, CustomerPortalService.method.listPortalWallets, overviewQueries.wallets)),
      qc.prefetchQuery(
        portalQuery(token, CustomerPortalService.method.listPortalSubscriptions, overviewQueries.subscriptions),
      ),
      qc.prefetchQuery(portalQuery(token, CustomerPortalService.method.getPortalOverdueBalance, {})),
      qc.prefetchQuery(portalQuery(token, CustomerPortalService.method.getPortalInvoiceCollection, {})),
    ]);
  },
  component: Overview,
});

function Overview() {
  return (
    <>
      <WalletsSection />
      <UsageSection />
      <InvoicesSection />
      <InfoSection />
    </>
  );
}
