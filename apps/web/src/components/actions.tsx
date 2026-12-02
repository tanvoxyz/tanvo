// Pieces of the actions entities share between their page's menu and the
// menu of their row in a list.
import { useQueryClient } from "@tanstack/react-query";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import type { MenuEntry } from "@tanvo/ui/menu";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";

/**
 * A Delete entry, after a separator, and the confirmation it opens; none
 * unless allowed. run deletes; deleted is the toast after it; onDeleted runs
 * then (leaving the page, say), before the queries are refetched.
 */
export function useDeleteEntry({
  allowed,
  title,
  description,
  warning,
  run,
  deleted,
  onDeleted,
}: {
  allowed: boolean;
  title: string;
  description: string;
  warning?: ReactNode;
  run: () => Promise<unknown>;
  deleted: string;
  onDeleted?: () => unknown;
}): { entries: MenuEntry[]; dialog: ReactNode } {
  const t = useT();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  if (!allowed) return { entries: [], dialog: null };
  return {
    entries: ["separator", { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setOpen(true) }],
    dialog: open && (
      <Confirm
        open
        onOpenChange={setOpen}
        danger
        title={title}
        description={description}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await run();
          toast(deleted, { type: "success" });
          if (onDeleted) await onDeleted();
          await queryClient.invalidateQueries();
        }}
      >
        {warning}
      </Confirm>
    ),
  };
}
