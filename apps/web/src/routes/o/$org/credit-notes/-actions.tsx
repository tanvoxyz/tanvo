// The actions on a credit note, shared by its page's menu and the menu of
// its row in the credit note tables.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { type CreditNote, CreditNoteService } from "@tanvo/proto/tanvo/creditnote/v1/credit_note_pb";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { ResendDialog } from "../invoices/-dialogs.tsx";
import { useCreditNoteDownload } from "./-lib.tsx";

/** The actions on a credit note: items, its menu; and dialogs, what they open. */
export function useCreditNoteActions(cn: CreditNote): { items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const download = useCreditNoteDownload();
  const voidCn = useMutation(CreditNoteService.method.voidCreditNote);
  const resend = useMutation(CreditNoteService.method.resendCreditNote);
  const retrySync = useMutation(CreditNoteService.method.retryCreditNoteSync);
  const retryTax = useMutation(CreditNoteService.method.retryCreditNoteTaxReporting);
  const [open, setOpen] = useState<"void" | "resend">();
  const creditNoteId = cn.id;
  const done = async (message: string) => {
    await queryClient.invalidateQueries();
    toast(message, { type: "success" });
  };
  const items: MenuEntry[] = [
    ...(cn.xmlFileAvailable
      ? [{ label: t("invoices.downloadXml"), icon: "download" as const, onClick: () => download.run(cn.id, "xml") }]
      : []),
    ...(org.can("credit_notes:send")
      ? [{ label: t("creditNotes.resend"), icon: "send" as const, onClick: () => setOpen("resend") }]
      : []),
    ...(cn.integrationSyncable && org.can("credit_notes:update")
      ? [
          {
            label: t("creditNotes.retrySync"),
            icon: "integrations" as const,
            onClick: async () => {
              await retrySync.mutateAsync({ creditNoteId });
              await done(t("invoices.syncQueued"));
            },
          },
        ]
      : []),
    ...(cn.taxProviderSyncable && org.can("credit_notes:update")
      ? [
          {
            label: t("creditNotes.retryTaxReporting"),
            icon: "taxes" as const,
            onClick: async () => {
              await retryTax.mutateAsync({ creditNoteId });
              await done(t("invoices.retried"));
            },
          },
        ]
      : []),
    {
      label: t("invoices.copyId"),
      icon: "copy",
      onClick: async () => {
        await navigator.clipboard.writeText(cn.id);
        toast(t("common.copied"), { type: "success" });
      },
    },
    ...(cn.voidable && org.can("credit_notes:void")
      ? ([
          "separator",
          { label: t("creditNotes.void"), icon: "void", danger: true, onClick: () => setOpen("void") },
        ] as MenuEntry[])
      : []),
  ];
  const dialogs = open && (
    <>
      <Confirm
        open={open === "void"}
        onOpenChange={(o) => !o && setOpen(undefined)}
        danger
        title={t("creditNotes.voidTitle", { number: cn.number })}
        description={t("creditNotes.voidHint")}
        confirmLabel={t("creditNotes.void")}
        onConfirm={async () => {
          await voidCn.mutateAsync({ creditNoteId });
          await done(t("creditNotes.voided"));
        }}
      />
      <ResendDialog
        open={open === "resend"}
        onOpenChange={(o) => !o && setOpen(undefined)}
        title={t("creditNotes.resend")}
        onSend={(r) => resend.mutateAsync({ creditNoteId, ...r })}
      />
    </>
  );
  return { items, dialogs };
}

/** The menu of a credit note's row: download the PDF, then its actions. */
export function CreditNoteRowMenu({ creditNote: cn }: { creditNote: CreditNote }) {
  const t = useT();
  const download = useCreditNoteDownload();
  const a = useCreditNoteActions(cn);
  const pdf: MenuEntry[] = cn.fileAvailable
    ? [{ label: t("invoices.downloadPdf"), icon: "filePdf", onClick: () => download.run(cn.id) }, "separator"]
    : [];
  return <RowMenu items={[...pdf, ...a.items]}>{a.dialogs}</RowMenu>;
}
