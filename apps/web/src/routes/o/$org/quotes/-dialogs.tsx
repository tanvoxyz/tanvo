// The lifecycle actions of quotes and their versions: approve, void, clone
// and the owners, as menu entries with the dialogs they open.
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { type Quote, QuoteService, type QuoteVersion, QuoteVersionStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { CustomerName } from "../invoices/-lib.tsx";
import { MultiPicker } from "../plans/-kit.tsx";
import { orderTypeKey, useMembers, versionLabel } from "./-lib.tsx";

const today = () => new Date().toISOString().slice(0, 10);

type Open = "approve" | "void" | "clone" | null;

/**
 * The actions of a version of a quote, by its status: a draft is edited,
 * approved or voided; a new version is cloned while none is approved.
 * Returns the menu entries and the dialogs to render.
 */
export function useVersionActions(
  quote: Quote,
  version: QuoteVersion | undefined,
  { latest = true, withEdit = true }: { latest?: boolean; withEdit?: boolean } = {},
): { items: MenuEntry[]; dialogs: ReactNode; approve: () => void } {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const [open, setOpen] = useState<Open>(null);
  const draft = version?.status === QuoteVersionStatus.DRAFT;
  const approved = quote.currentVersion?.status === QuoteVersionStatus.APPROVED;
  const items: MenuEntry[] = [];
  if (version && draft) {
    if (withEdit && org.can("quotes:update"))
      items.push({
        label: t("common.edit"),
        icon: "edit",
        onClick: () =>
          navigate({
            to: "/o/$org/quotes/$quoteId/versions/$versionId/edit",
            params: { org: org.id, quoteId: quote.id, versionId: version.id },
          }),
      });
    if (org.can("quotes:approve"))
      items.push({ label: t("quotes.approve"), icon: "check", onClick: () => setOpen("approve") });
  }
  if (version && latest && !approved && org.can("quotes:clone"))
    items.push({ label: t("quotes.newVersion"), icon: "duplicate", onClick: () => setOpen("clone") });
  if (version && draft && org.can("quotes:void"))
    items.push(...(items.length ? (["separator"] as const) : []), {
      label: t("quotes.void"),
      icon: "void",
      danger: true,
      onClick: () => setOpen("void"),
    });
  const dialogs = version && (
    <>
      <ApproveDialog
        quote={quote}
        version={version}
        open={open === "approve"}
        onOpenChange={(o) => !o && setOpen(null)}
      />
      <VoidVersion quote={quote} version={version} open={open === "void"} onOpenChange={(o) => !o && setOpen(null)} />
      <CloneVersion quote={quote} version={version} open={open === "clone"} onOpenChange={(o) => !o && setOpen(null)} />
    </>
  );
  return { items, dialogs, approve: () => setOpen("approve") };
}

/** Approves a draft version and generates its order form, with an optional expiry. */
export function ApproveDialog({
  quote,
  version,
  open,
  onOpenChange,
}: {
  quote: Quote;
  version: QuoteVersion;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [expires, setExpires] = useState("");
  const approve = useMutation(QuoteService.method.approveQuoteVersion);
  const past = !!expires && expires < today();
  const submit = async () => {
    if (past) return;
    const res = await approve.mutateAsync({
      quoteId: quote.id,
      versionId: version.id,
      expiresAt: expires ? timestampFromDate(new Date(`${expires}T23:59:59Z`)) : undefined,
    });
    await queryClient.invalidateQueries();
    toast(t("quotes.approved"), { type: "success" });
    onOpenChange(false);
    const form = res.orderForm;
    if (form && org.can("order_forms:read"))
      await navigate({ to: "/o/$org/quotes/order-forms/$orderFormId", params: { org: org.id, orderFormId: form.id } });
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("quotes.approveTitle", { number: versionLabel(quote.number, version.version) })}
      description={t("quotes.approveHint")}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" loading={approve.isPending} disabled={past} onClick={submit}>
            {t("quotes.approve")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Callout tone="info">{t("quotes.approveCallout")}</Callout>
        <DescriptionList
          items={[
            { label: t("quotes.number"), value: <span className="font-mono">{quote.number}</span> },
            { label: t("quotes.customer"), value: <CustomerName id={quote.customerId} /> },
            { label: t("quotes.orderType"), value: t(orderTypeKey(quote.orderType)) },
            { label: t("quotes.version"), value: `v${version.version}` },
          ]}
        />
        <Field
          label={t("quotes.orderFormExpiry")}
          description={t("quotes.orderFormExpiryHint")}
          optional
          error={past ? t("quotes.dateInPast") : undefined}
        >
          <Input type="date" min={today()} value={expires} onChange={(e) => setExpires(e.target.value)} />
        </Field>
      </div>
    </Dialog>
  );
}

function VoidVersion({
  quote,
  version,
  open,
  onOpenChange,
}: {
  quote: Quote;
  version: QuoteVersion;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const voidVersion = useMutation(QuoteService.method.voidQuoteVersion);
  return (
    <Confirm
      open={open}
      onOpenChange={onOpenChange}
      danger
      title={t("quotes.voidTitle", { number: versionLabel(quote.number, version.version) })}
      description={t("quotes.voidHint")}
      confirmLabel={t("quotes.void")}
      onConfirm={async () => {
        await voidVersion.mutateAsync({ quoteId: quote.id, versionId: version.id });
        await queryClient.invalidateQueries();
        toast(t("quotes.voided"), { type: "success" });
      }}
    />
  );
}

function CloneVersion({
  quote,
  version,
  open,
  onOpenChange,
}: {
  quote: Quote;
  version: QuoteVersion;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const clone = useMutation(QuoteService.method.cloneQuoteVersion);
  const draft = version.status === QuoteVersionStatus.DRAFT;
  return (
    <Confirm
      open={open}
      onOpenChange={onOpenChange}
      title={t("quotes.newVersionTitle")}
      description={draft ? t("quotes.newVersionSupersedes") : t("quotes.newVersionHint")}
      confirmLabel={t("quotes.newVersion")}
      onConfirm={async () => {
        const res = await clone.mutateAsync({ quoteId: quote.id, versionId: version.id });
        await queryClient.invalidateQueries();
        toast(t("quotes.versionCreated"), { type: "success" });
        const next = res.version;
        if (next && org.can("quotes:update"))
          await navigate({
            to: "/o/$org/quotes/$quoteId/versions/$versionId/edit",
            params: { org: org.id, quoteId: quote.id, versionId: next.id },
          });
      }}
    />
  );
}

/** Edits the owners of a quote. */
export function OwnersDialog({
  quote,
  open,
  onOpenChange,
}: {
  quote: Quote;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const members = useMembers();
  const [owners, setOwners] = useState<string[]>(quote.ownerIds);
  const update = useMutation(QuoteService.method.updateQuote);
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (o) setOwners(quote.ownerIds);
        onOpenChange(o);
      }}
      title={t("quotes.editOwners")}
      description={t("quotes.ownersHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={update.isPending}
            onClick={async () => {
              await update.mutateAsync({
                quote: { id: quote.id, ownerIds: owners },
                updateMask: { paths: ["owner_ids"] },
              });
              await queryClient.invalidateQueries();
              toast(t("common.saved"), { type: "success" });
              onOpenChange(false);
            }}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <MultiPicker
        aria-label={t("quotes.owners")}
        items={members.items}
        value={owners}
        onChange={setOwners}
        loading={members.loading}
        placeholder={t("quotes.addOwner")}
      />
    </Dialog>
  );
}

/** The menu of a quote's row: preview, then the actions on its current version. */
export function QuoteRowMenu({ quote }: { quote: Quote }) {
  const t = useT();
  const org = useOrg();
  const current = quote.currentVersion;
  const a = useVersionActions(quote, current);
  const preview: MenuEntry[] = current
    ? [
        {
          label: t("quotes.preview"),
          icon: "show",
          render: (
            <Link
              to="/o/$org/quotes/$quoteId/versions/$versionId"
              params={{ org: org.id, quoteId: quote.id, versionId: current.id }}
            />
          ),
        },
        "separator",
      ]
    : [];
  return <RowMenu items={[...preview, ...a.items]}>{a.dialogs}</RowMenu>;
}
