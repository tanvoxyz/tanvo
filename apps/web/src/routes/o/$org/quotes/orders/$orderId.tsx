import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import {
  ExecutionMode,
  type Order,
  OrderFormService,
  OrderService,
  OrderStatus,
  OrderType,
} from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Breadcrumbs, DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumValues } from "~/lib/proto.ts";
import { errorMessage } from "~/lib/query.ts";
import { CustomerName } from "../../invoices/-lib.tsx";
import { ItemsView } from "../-billing.tsx";
import { itemsOf } from "../-items.ts";
import { executionModeKey, OrderFormRef, OrderStatusBadge, orderTypeKey, QuoteRef, SubscriptionRef } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/orders/$orderId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, OrderService.method.getOrder, { orderId: params.orderId }),
  component: OrderDetail,
});

function OrderDetail() {
  const t = useT();
  const org = useOrg();
  const { orderId } = Route.useParams();
  const order = useSuspenseQuery(OrderService.method.getOrder, { orderId }).data.order!;
  const form = useQuery(OrderFormService.method.getOrderForm, { orderFormId: order.orderFormId }).data?.orderForm;
  const [open, setOpen] = useState<"execute" | "edit" | null>(null);
  const created = order.status === OrderStatus.CREATED;
  const rec = order.executionRecord;
  const items: MenuEntry[] = [
    {
      label: t("quotes.viewOrderForm"),
      icon: "orderForms",
      render: (
        <Link to="/o/$org/quotes/order-forms/$orderFormId" params={{ org: org.id, orderFormId: order.orderFormId }} />
      ),
    },
    ...(created && org.can("orders:update")
      ? [{ label: t("quotes.editOrder"), icon: "edit" as const, onClick: () => setOpen("edit") }]
      : []),
  ];

  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/quotes/orders" params={{ org: org.id }}>
                {t("quotes.tabOrders")}
              </Link>,
              order.number,
            ]}
          />
        }
        title={<span className="font-mono">{order.number}</span>}
        badges={<OrderStatusBadge status={order.status} />}
        description={<CustomerName id={order.customerId} />}
        actions={
          <>
            {(created || order.status === OrderStatus.FAILED) && org.can("orders:execute") && (
              <Button variant="primary" icon="play" onClick={() => setOpen("execute")}>
                {order.status === OrderStatus.FAILED ? t("quotes.retryExecution") : t("quotes.execute")}
              </Button>
            )}
            <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
          </>
        }
      />
      <div className="flex flex-col gap-6 px-6 pb-10">
        {rec && rec.errors.length > 0 && (
          <Callout tone="danger" title={t("quotes.executionFailed")}>
            <ul className="list-disc pl-5">
              {rec.errors.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          </Callout>
        )}
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("quotes.number"), value: <span className="font-mono">{order.number}</span> },
                {
                  label: t("quotes.customer"),
                  value: (
                    <Link
                      to="/o/$org/customers/$customerId"
                      params={{ org: org.id, customerId: order.customerId }}
                      className="hover:underline"
                    >
                      <CustomerName id={order.customerId} />
                    </Link>
                  ),
                },
                { label: t("quotes.orderType"), value: t(orderTypeKey(order.orderType)) },
                { label: t("common.currency"), value: order.currency || "—" },
                {
                  label: t("quotes.orderForm"),
                  value: (
                    <Link
                      to="/o/$org/quotes/order-forms/$orderFormId"
                      params={{ org: org.id, orderFormId: order.orderFormId }}
                      className="hover:underline"
                    >
                      <OrderFormRef id={order.orderFormId} />
                    </Link>
                  ),
                },
                {
                  label: t("quotes.sourceQuote"),
                  value: form ? (
                    <Link
                      to="/o/$org/quotes/$quoteId/versions/$versionId"
                      params={{ org: org.id, quoteId: form.quoteId, versionId: form.quoteVersionId }}
                      className="hover:underline"
                    >
                      <QuoteRef quoteId={form.quoteId} versionId={form.quoteVersionId} number={form.quoteNumber} />
                    </Link>
                  ) : (
                    "—"
                  ),
                },
                {
                  label: t("quotes.executionModeLabel"),
                  value: order.executionMode ? t(executionModeKey(order.executionMode)) : "—",
                },
                {
                  label: t("quotes.executeAt"),
                  value: order.executeAt ? (
                    <DateTime value={dateOf(order.executeAt)} time />
                  ) : (
                    t("quotes.manualExecution")
                  ),
                },
                order.executedAt && {
                  label: t("quotes.executedAt"),
                  value: <DateTime value={dateOf(order.executedAt)} time />,
                },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(order.createdAt)} time /> },
              ]}
            />
          </Card>
        </Section>
        {rec && order.status === OrderStatus.EXECUTED && (
          <Section title={t("quotes.executionRecord")} description={t("quotes.executionRecordHint")}>
            <Card>
              <DescriptionList
                columns={2}
                items={[
                  { label: t("quotes.executionModeLabel"), value: t(executionModeKey(rec.executionMode)) },
                  rec.executedAt && {
                    label: t("quotes.executedAt"),
                    value: <DateTime value={dateOf(rec.executedAt)} time />,
                  },
                  !!rec.invoiceId && {
                    label: t("quotes.invoice"),
                    value: (
                      <Link
                        to="/o/$org/invoices/$invoiceId"
                        params={{ org: org.id, invoiceId: rec.invoiceId }}
                        className="hover:underline"
                      >
                        {t("quotes.viewInvoice")}
                      </Link>
                    ),
                  },
                  rec.subscriptionIds.length > 0 && {
                    label: t("quotes.subscriptions"),
                    value: <Refs ids={rec.subscriptionIds} render={(id) => <SubscriptionRef id={id} />} />,
                  },
                  rec.terminatedSubscriptionIds.length > 0 && {
                    label: t("quotes.terminatedSubscriptions"),
                    value: <Refs ids={rec.terminatedSubscriptionIds} render={(id) => <SubscriptionRef id={id} />} />,
                  },
                  rec.appliedCouponIds.length > 0 && {
                    label: t("quotes.appliedCoupons"),
                    value: t("quotes.couponsCount", { count: rec.appliedCouponIds.length }),
                  },
                  rec.walletIds.length > 0 && {
                    label: t("quotes.wallets"),
                    value: (
                      <Refs
                        ids={rec.walletIds}
                        render={(id) => (
                          <Link
                            to="/o/$org/customers/$customerId/wallets/$walletId"
                            params={{ org: org.id, customerId: order.customerId, walletId: id }}
                            className="font-mono hover:underline"
                          >
                            {id.slice(0, 8)}
                          </Link>
                        )}
                      />
                    ),
                  },
                ]}
              />
            </Card>
          </Section>
        )}
        <Section title={t("quotes.billingItems")}>
          <ItemsView orderType={order.orderType} items={itemsOf(order.billingSnapshot)} currency={order.currency} />
        </Section>
      </div>
      {open === "execute" && <ExecuteDialog order={order} onClose={() => setOpen(null)} />}
      {open === "edit" && <EditOrderDialog order={order} onClose={() => setOpen(null)} />}
    </Main>
  );
}

function Refs({ ids, render }: { ids: readonly string[]; render: (id: string) => ReactNode }) {
  return (
    <span className="flex flex-col gap-1">
      {ids.map((id) => (
        <span key={id}>{render(id)}</span>
      ))}
    </span>
  );
}

function ModeField({ value, onChange }: { value: ExecutionMode; onChange: (m: ExecutionMode) => void }) {
  const t = useT();
  return (
    <RadioGroup
      cards
      aria-label={t("quotes.executionModeLabel")}
      value={String(value || ExecutionMode.EXECUTE)}
      onValueChange={(v) => onChange(Number(v) as ExecutionMode)}
      options={enumValues(ExecutionMode).map((m) => ({
        value: String(m),
        label: t(executionModeKey(m)),
        description: t(m === ExecutionMode.EXECUTE ? "quotes.executeHint" : "quotes.orderOnlyHint"),
      }))}
    />
  );
}

function ExecuteDialog({ order, onClose }: { order: Order; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<ExecutionMode>(order.executionMode || ExecutionMode.EXECUTE);
  const execute = useMutation(OrderService.method.executeOrder, { meta: { silent: true } });
  const retry = order.status === OrderStatus.FAILED;
  const what =
    order.orderType === OrderType.ONE_OFF
      ? t("quotes.executeOneOff")
      : order.orderType === OrderType.SUBSCRIPTION_AMENDMENT
        ? t("quotes.executeAmendment")
        : t("quotes.executeCreation");
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("quotes.executeTitle", { number: order.number })}
      description={what}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            icon="play"
            loading={execute.isPending}
            onClick={async () => {
              try {
                await execute.mutateAsync({ orderId: order.id, executionMode: retry ? undefined : mode });
                toast(t("quotes.executed"), { type: "success" });
              } catch (err) {
                toast(t("quotes.executionFailed"), { type: "error", description: errorMessage(err) });
              }
              await queryClient.invalidateQueries();
              onClose();
            }}
          >
            {retry ? t("quotes.retryExecution") : t("quotes.execute")}
          </Button>
        </>
      }
    >
      {retry ? (
        <p className="text-body text-fg-muted">{t("quotes.retryHint")}</p>
      ) : (
        <ModeField value={mode} onChange={setMode} />
      )}
    </Dialog>
  );
}

const localInput = (d: Date | undefined) => {
  if (!d) return "";
  const local = new Date(d.getTime() - d.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
};

function EditOrderDialog({ order, onClose }: { order: Order; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<ExecutionMode>(order.executionMode || ExecutionMode.EXECUTE);
  const [at, setAt] = useState(localInput(dateOf(order.executeAt)));
  const update = useMutation(OrderService.method.updateOrder);
  const when = at ? new Date(at) : undefined;
  const past = !!when && when.getTime() <= Date.now();
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("quotes.editOrder")}
      description={t("quotes.editOrderHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={update.isPending}
            disabled={past}
            onClick={async () => {
              await update.mutateAsync({
                order: { id: order.id, executionMode: mode, executeAt: when ? timestampFromDate(when) : undefined },
                updateMask: { paths: ["execution_mode", "execute_at"] },
              });
              await queryClient.invalidateQueries();
              toast(t("common.saved"), { type: "success" });
              onClose();
            }}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <ModeField value={mode} onChange={setMode} />
        <Field
          label={t("quotes.executeAt")}
          optional
          description={t("quotes.executeAtEditHint")}
          error={past ? t("quotes.executeAtPast") : undefined}
        >
          <Input type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />
        </Field>
      </div>
    </Dialog>
  );
}
