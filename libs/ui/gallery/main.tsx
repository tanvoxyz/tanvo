// The gallery page: each component in its states, under a locale and a theme
// chosen at the top. Its own labels are not translated: it is a tool for
// developers.
import "./styles.css";
import { type Locale, loadMessages, locales, type Messages } from "@tanvo/design/strings";
import { type ReactNode, StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Avatar } from "../src/avatar.tsx";
import { Badge, type Tone } from "../src/badge.tsx";
import { Button, type ButtonVariant } from "../src/button.tsx";
import { Card, Section, Stat } from "../src/card.tsx";
import { Chart, type ChartDatum, Sparkline } from "../src/chart.tsx";
import { Checkbox, RadioGroup, Switch } from "../src/checkbox.tsx";
import { Combobox, type ComboboxItem } from "../src/combobox.tsx";
import { CopyValue, SecretValue } from "../src/copy.tsx";
import { type Column, DataTable } from "../src/data-table.tsx";
import { Confirm, Dialog } from "../src/dialog.tsx";
import { Callout, EmptyState } from "../src/empty.tsx";
import { Field } from "../src/field.tsx";
import { I18nProvider, useFormat } from "../src/i18n.tsx";
import { Icon, type IconName } from "../src/icon.tsx";
import { Input, Textarea } from "../src/input.tsx";
import { Menu } from "../src/menu.tsx";
import { DateTime, Money } from "../src/money.tsx";
import { Breadcrumbs, Code, DescriptionList, Kbd, PageHeader } from "../src/page.tsx";
import { Select } from "../src/select.tsx";
import { Skeleton, SkeletonText } from "../src/skeleton.tsx";
import { Spinner } from "../src/spinner.tsx";
import { Segmented, Tabs } from "../src/tabs.tsx";
import { ToastProvider, toast } from "../src/toast.tsx";
import { Tooltip, TooltipProvider } from "../src/tooltip.tsx";

type Theme = "system" | "light" | "dark";

function Specimen({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3" id={title.toLowerCase().replaceAll(" ", "-")}>
      <h2 className="text-headline text-fg">{title}</h2>
      <div className="flex flex-col gap-4 rounded-lg border border-border bg-background p-6">{children}</div>
    </section>
  );
}

const Row = ({ children }: { children: ReactNode }) => (
  <div className="flex flex-wrap items-center gap-3">{children}</div>
);

const months = [
  "2025-11",
  "2025-12",
  "2026-01",
  "2026-02",
  "2026-03",
  "2026-04",
  "2026-05",
  "2026-06",
  "2026-07",
  "2026-08",
  "2026-09",
  "2026-10",
];
const revenue = [4200, 5100, 4800, 6300, 7200, 6900, 8100, 9400, 8800, 10200, 11800, 12600];
const monthData = (values: (i: number) => Record<string, number>): ChartDatum[] =>
  months.map((m, i) => ({ label: m.slice(5), title: m, values: values(i) }));

type Row = { id: string; name: string; email: string; currency: string; amount: string };
const rows: Row[] = [
  { id: "1", name: "Globex Corporation", email: "billing@globex.test", currency: "USD", amount: "12400.50" },
  { id: "2", name: "Initech LLC", email: "ap@initech.test", currency: "EUR", amount: "980" },
  { id: "3", name: "Umbrella Corp", email: "finance@umbrella.test", currency: "JPY", amount: "1500000" },
];
const columns: Column<Row>[] = [
  { accessorKey: "name", header: "Name" },
  { accessorKey: "email", header: "Email" },
  {
    accessorKey: "amount",
    header: "Balance",
    meta: { align: "end" },
    cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} />,
  },
];

const countries: ComboboxItem[] = [
  { value: "FR", label: "France" },
  { value: "DE", label: "Germany" },
  { value: "JP", label: "Japan" },
  { value: "US", label: "United States" },
];

function Gallery({
  locale,
  setLocale,
  theme,
  setTheme,
}: {
  locale: Locale;
  setLocale: (l: Locale) => void;
  theme: Theme;
  setTheme: (t: Theme) => void;
}) {
  const f = useFormat();
  const [tab, setTab] = useState("overview");
  const [seg, setSeg] = useState<"day" | "week" | "month">("week");
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [country, setCountry] = useState<ComboboxItem | null>(countries[0]);
  const [on, setOn] = useState(true);
  const variants: ButtonVariant[] = ["primary", "accent", "secondary", "ghost", "danger"];
  const tones: Tone[] = ["neutral", "accent", "success", "warning", "danger", "info", "violet"];
  const icons: IconName[] = [
    "home",
    "customers",
    "invoices",
    "plans",
    "wallets",
    "analytics",
    "settings",
    "search",
    "add",
    "edit",
    "delete",
    "copy",
    "download",
    "warning",
    "success",
    "info",
  ];
  const money = (v: number) => f.money(String(v), "USD");
  const compact = (v: number) => f.money(String(v), "USD", { compact: true });

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-10 px-6 py-10">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h1 className="text-title-1 text-fg">Tanvo UI</h1>
          <p className="text-callout text-fg-muted">The components of the console in every state.</p>
        </div>
        <Row>
          <div className="w-32">
            <Select
              aria-label="Locale"
              value={locale}
              onValueChange={setLocale}
              options={locales.map((l) => ({ value: l, label: l }))}
            />
          </div>
          <Segmented
            aria-label="Theme"
            value={theme}
            onValueChange={setTheme}
            options={[
              { value: "system", label: <Icon name="system" size={14} />, "aria-label": "System" },
              { value: "light", label: <Icon name="light" size={14} />, "aria-label": "Light" },
              { value: "dark", label: <Icon name="dark" size={14} />, "aria-label": "Dark" },
            ]}
          />
        </Row>
      </header>

      <Specimen title="Buttons">
        {(["sm", "md", "lg"] as const).map((size) => (
          <Row key={size}>
            {variants.map((v) => (
              <Button key={v} variant={v} size={size}>
                {v}
              </Button>
            ))}
            <Button size={size} icon="add">
              With icon
            </Button>
            <Button size={size} icon="more" aria-label="More" />
            <Button size={size} loading>
              Loading
            </Button>
            <Button size={size} disabled>
              Disabled
            </Button>
          </Row>
        ))}
      </Specimen>

      <Specimen title="Badges and avatars">
        <Row>
          {tones.map((t) => (
            <Badge key={t} tone={t}>
              {t}
            </Badge>
          ))}
        </Row>
        <Row>
          {tones.map((t) => (
            <Badge key={t} tone={t} dot>
              {t}
            </Badge>
          ))}
        </Row>
        <Row>
          <Avatar name="Globex Corporation" size={44} square />
          <Avatar name="Ada Lovelace" size={32} />
          <Avatar name="Initech" size={24} />
          <Spinner />
          <Kbd>⌘K</Kbd>
          <Code>sub_01HZX…</Code>
        </Row>
      </Specimen>

      <Specimen title="Icons">
        <Row>
          {icons.map((n) => (
            <Tooltip key={n} content={n}>
              <span className="flex size-9 items-center justify-center rounded-md border border-border text-fg-muted">
                <Icon name={n} size={18} />
              </span>
            </Tooltip>
          ))}
        </Row>
      </Specimen>

      <Specimen title="Forms">
        <div className="grid gap-4 md:grid-cols-2">
          <Field label="Name" description="As shown on invoices.">
            <Input placeholder="Globex Corporation" />
          </Field>
          <Field label="External ID" error="This value is already used.">
            <Input defaultValue="globex" />
          </Field>
          <Field label="Country" optional>
            <Combobox items={countries} value={country} onValueChange={setCountry} />
          </Field>
          <Field label="Currency">
            <Select defaultValue="USD" options={["USD", "EUR", "JPY"].map((c) => ({ value: c, label: c }))} />
          </Field>
          <Field label="Notes" className="md:col-span-2">
            <Textarea rows={3} />
          </Field>
        </div>
        <Row>
          <Checkbox defaultChecked label="Display in invoice" />
          <Checkbox indeterminate label="Some selected" />
          <Switch checked={on} onCheckedChange={setOn} label="Sync with provider" />
        </Row>
        <RadioGroup
          aria-label="Type"
          defaultValue="company"
          options={[
            { value: "company", label: "Company" },
            { value: "individual", label: "Individual" },
          ]}
        />
      </Specimen>

      <Specimen title="Figures">
        <div className="grid gap-4 md:grid-cols-3">
          <Stat
            label="Gross revenue"
            value={money(95400)}
            change={{ value: 0.12, label: "12%" }}
            hint="vs last month"
          />
          <Stat label="Churn" value="2.4%" change={{ value: 0.3, label: "0.3 pt", invert: true }} />
          <Stat label="Loading" value="" loading />
        </div>
        <Card className="flex flex-col gap-2">
          <span className="text-callout text-fg-muted">Sparkline</span>
          <Sparkline values={revenue} />
        </Card>
        <DescriptionList
          columns={3}
          items={[
            { label: "Amount", value: <Money amount="1234.5" currency="EUR" /> },
            { label: "Compact", value: <Money amount="1234567" currency="USD" compact /> },
            { label: "Date", value: <DateTime value={new Date()} time /> },
            { label: "Relative", value: <DateTime value={new Date(Date.now() - 3_600_000)} relative /> },
            { label: "Copy", value: <CopyValue value="cus_01HZXK3" /> },
            { label: "Secret", value: <SecretValue value="sk_live_0123456789abcdef" /> },
          ]}
        />
      </Specimen>

      <Specimen title="Charts">
        <div className="grid gap-6 lg:grid-cols-2">
          <Chart
            label="Gross revenue"
            data={monthData((i) => ({ v: revenue[i] }))}
            series={[{ key: "v", label: "Revenue" }]}
            format={money}
            formatTick={compact}
          />
          <Chart
            kind="area"
            label="MRR"
            data={monthData((i) => ({ v: revenue[i] * 0.7 }))}
            series={[{ key: "v", label: "MRR", color: "var(--tanvo-color-chart-2)" }]}
            format={money}
            formatTick={compact}
          />
          <Chart
            label="Collection"
            stacked
            data={monthData((i) => ({ paid: revenue[i] * 0.8, pending: revenue[i] * 0.15, failed: revenue[i] * 0.05 }))}
            series={[
              { key: "paid", label: "Paid", color: "var(--tanvo-color-success)" },
              { key: "pending", label: "Pending", color: "var(--tanvo-color-warning)" },
              { key: "failed", label: "Failed", color: "var(--tanvo-color-danger)" },
            ]}
            format={money}
            formatTick={compact}
          />
          <Chart
            kind="line"
            label="Usage"
            data={monthData((i) => ({ api: 100 + i * 20, storage: 60 + ((i * 37) % 50), seats: 40 + i * 5 }))}
            series={[
              { key: "api", label: "api_calls" },
              { key: "storage", label: "storage_gb" },
              { key: "seats", label: "seats" },
            ]}
          />
          <Chart
            label="Grouped"
            data={monthData((i) => ({ a: revenue[i], b: revenue[i] * 0.6 })).slice(-6)}
            series={[
              { key: "a", label: "This year" },
              { key: "b", label: "Last year" },
            ]}
            format={money}
            formatTick={compact}
          />
          <Chart label="Loading" data={[]} series={[]} loading />
        </div>
      </Specimen>

      <Specimen title="Table">
        <DataTable
          aria-label="Customers"
          columns={columns}
          data={rows}
          getRowId={(r) => r.id}
          onRowClick={() => toast("Row clicked")}
        />
        <DataTable aria-label="Loading" columns={columns} data={[]} getRowId={(r) => r.id} loading />
      </Specimen>

      <Specimen title="Navigation">
        <PageHeader
          breadcrumbs={
            <Breadcrumbs
              items={[
                <a key="c" href="#navigation">
                  Customers
                </a>,
                "Globex",
              ]}
            />
          }
          avatar={<Avatar name="Globex" size={44} square />}
          title="Globex Corporation"
          badges={<Badge tone="violet">Partner</Badge>}
          description="globex · Customer since October 2026"
          actions={
            <>
              <Button icon="edit">Edit</Button>
              <Menu
                trigger={<Button icon="more" aria-label="More" />}
                items={[
                  { label: "Copy portal link", icon: "link", onClick: () => toast("Copied", { type: "success" }) },
                  "separator",
                  { label: "Delete", icon: "delete", danger: true, onClick: () => setConfirm(true) },
                ]}
              />
            </>
          }
          className="px-0 pt-0"
        />
        <Tabs
          value={tab}
          onValueChange={setTab}
          tabs={[
            { value: "overview", label: "Overview" },
            { value: "subscriptions", label: "Subscriptions", count: 3 },
            { value: "invoices", label: "Invoices", count: 12 },
          ]}
        />
        <Segmented
          value={seg}
          onValueChange={setSeg}
          options={[
            { value: "day", label: "Day" },
            { value: "week", label: "Week" },
            { value: "month", label: "Month" },
          ]}
        />
      </Specimen>

      <Specimen title="Feedback">
        <Callout tone="info">Invoices are finalized at the end of the grace period.</Callout>
        <Callout tone="warning">The tax provider could not compute taxes for this customer.</Callout>
        <Callout tone="danger">The payment failed: card declined.</Callout>
        <Callout tone="success">The webhook endpoint answered.</Callout>
        <Row>
          <Button onClick={() => toast("Customer created", { type: "success" })}>Success toast</Button>
          <Button onClick={() => toast("Request failed", { type: "error", description: "Try again later." })}>
            Error toast
          </Button>
          <Button onClick={() => setOpen(true)}>Dialog</Button>
          <Button variant="danger" onClick={() => setConfirm(true)}>
            Confirm
          </Button>
        </Row>
        <Section title="Empty state">
          <Card>
            <EmptyState
              icon="customers"
              title="No customers yet"
              description="Create one to start billing."
              actions={
                <Button variant="primary" icon="add">
                  New customer
                </Button>
              }
            />
          </Card>
        </Section>
        <div className="flex flex-col gap-2">
          <Skeleton className="h-8 w-48" />
          <SkeletonText lines={3} />
        </div>
      </Specimen>

      <Dialog
        open={open}
        onOpenChange={setOpen}
        title="Apply a coupon"
        description="The coupon applies from the next invoice."
        footer={
          <>
            <Button variant="ghost" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button variant="primary" onClick={() => setOpen(false)}>
              Apply
            </Button>
          </>
        }
      >
        <Field label="Coupon">
          <Select defaultValue="spring" options={[{ value: "spring", label: "SPRING25" }]} />
        </Field>
      </Dialog>
      <Confirm
        open={confirm}
        onOpenChange={setConfirm}
        danger
        title="Delete Globex Corporation?"
        description="Its subscriptions are terminated. This cannot be undone."
        confirmLabel="Delete"
        onConfirm={() => toast("Deleted", { type: "success" })}
      />
    </div>
  );
}

function App() {
  const [locale, setLocale] = useState<Locale>("en");
  const [messages, setMessages] = useState<Messages>();
  const [theme, setTheme] = useState<Theme>("system");
  useEffect(() => {
    let live = true;
    loadMessages[locale]().then((m) => live && setMessages(m));
    document.documentElement.lang = locale;
    return () => {
      live = false;
    };
  }, [locale]);
  useEffect(() => {
    if (theme === "system") delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = theme;
  }, [theme]);
  if (!messages) return null;
  return (
    <I18nProvider value={{ locale, messages }}>
      <TooltipProvider delay={400}>
        <ToastProvider>
          <Gallery locale={locale} setLocale={setLocale} theme={theme} setTheme={setTheme} />
        </ToastProvider>
      </TooltipProvider>
    </I18nProvider>
  );
}

const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
