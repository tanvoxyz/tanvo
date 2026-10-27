// A page of the console whose content is not built yet.
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import type { IconName } from "@tanvo/ui/icon";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";

/** The header of a page and an empty body. */
export function Stub({ title, icon }: { title: MessageKey; icon: IconName }) {
  const t = useT();
  return (
    <Main>
      <PageHeader title={t(title)} />
      <EmptyState icon={icon} title={t("common.empty")} />
    </Main>
  );
}
