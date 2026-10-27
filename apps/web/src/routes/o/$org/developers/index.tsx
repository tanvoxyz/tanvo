import { createFileRoute, Navigate } from "@tanstack/react-router";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Main } from "@tanvo/ui/shell";
import { useOrg } from "~/lib/org.tsx";
import { useDeveloperSections } from "./-sections.ts";

export const Route = createFileRoute("/o/$org/developers/")({
  component: DevelopersHome,
});

/** The first developers section the member may open. */
function DevelopersHome() {
  const t = useT();
  const org = useOrg();
  const first = useDeveloperSections()
    .flatMap((g) => g.items)
    .find((i) => !i.permission || org.can(i.permission));
  if (first) return <Navigate to={first.to} params={{ org: org.id }} replace />;
  return (
    <Main>
      <EmptyState icon="lock" title={t("common.forbidden")} description={t("common.forbiddenHint")} />
    </Main>
  );
}
