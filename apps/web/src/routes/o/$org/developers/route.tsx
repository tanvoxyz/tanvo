import { createFileRoute, Outlet } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { SectionLayout } from "../settings/-layout.tsx";
import { useDeveloperSections } from "./-sections.ts";

export const Route = createFileRoute("/o/$org/developers")({
  component: DevelopersLayout,
});

function DevelopersLayout() {
  const t = useT();
  return (
    <SectionLayout title={t("nav.developers")} groups={useDeveloperSections()}>
      <Outlet />
    </SectionLayout>
  );
}
