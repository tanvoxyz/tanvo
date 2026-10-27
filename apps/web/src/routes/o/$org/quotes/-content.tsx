// The text of a quote version: Markdown with {{variable}} mentions and
// images uploaded to the quote, referenced as image:<id>. The editor
// inserts mentions and images; the preview renders the subset of
// Markdown quotes use (headings, paragraphs, lists, quotes, rules,
// emphasis, code, links and images) without raw HTML.
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { QuoteService } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { Textarea } from "@tanvo/ui/input";
import { Menu } from "@tanvo/ui/menu";
import { Segmented } from "@tanvo/ui/tabs";
import { toast } from "@tanvo/ui/toast";
import { Fragment, type ReactNode, useRef, useState } from "react";

/** The variables a quote's text can mention, in the order the editor lists them. */
export const mentionVariables = [
  "customer_name",
  "customer_email",
  "organization_name",
  "organization_logo",
  "billing_entity_name",
  "billing_entity_legal_name",
  "billing_entity_address",
  "billing_entity_tax_id",
  "billing_entity_email",
  "quote_number",
  "quote_date",
  "quote_version",
  "quote_currency",
  "commercial_terms_term_duration",
  "commercial_terms_start_date",
  "commercial_terms_payment_terms",
] as const;

const variableKey = (name: string) =>
  `quotes.variable.${name.replace(/_([a-z])/g, (_, c: string) => c.toUpperCase())}` as MessageKey;

const IMAGE_TYPES = ["image/png", "image/jpeg", "image/webp", "image/gif"];
const IMAGE_MAX = 5 * 1024 * 1024;

/** Edits a version's text, with a preview rendering the mentions and images. */
export function ContentEditor({
  quoteId,
  value,
  onChange,
  variables,
  images,
}: {
  quoteId: string;
  value: string;
  onChange: (v: string) => void;
  variables: JsonObject | undefined;
  images: Record<string, string>;
}) {
  const t = useT();
  const [mode, setMode] = useState<"write" | "preview">("write");
  const area = useRef<HTMLTextAreaElement>(null);
  const file = useRef<HTMLInputElement>(null);
  const [uploaded, setUploaded] = useState<Record<string, string>>({});
  const addImage = useMutation(QuoteService.method.addQuoteImage);

  const insert = (text: string) => {
    const el = area.current;
    const start = el?.selectionStart ?? value.length;
    const end = el?.selectionEnd ?? value.length;
    onChange(value.slice(0, start) + text + value.slice(end));
    requestAnimationFrame(() => {
      if (!el) return;
      el.focus();
      el.setSelectionRange(start + text.length, start + text.length);
    });
  };

  const upload = async (f: File) => {
    if (!IMAGE_TYPES.includes(f.type)) {
      toast(t("quotes.imageType"), { type: "error" });
      return;
    }
    if (f.size >= IMAGE_MAX) {
      toast(t("quotes.imageTooLarge"), { type: "error" });
      return;
    }
    const data = await new Promise<string>((resolve, reject) => {
      const r = new FileReader();
      r.onload = () => resolve(String(r.result));
      r.onerror = () => reject(r.error);
      r.readAsDataURL(f);
    });
    const res = await addImage.mutateAsync({ quoteId, image: data });
    setUploaded((u) => ({ ...u, [res.id]: res.url }));
    insert(`\n![${f.name.replace(/[[\]]/g, "")}](image:${res.id})\n`);
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Segmented
          size="sm"
          aria-label={t("quotes.content")}
          value={mode}
          onValueChange={setMode}
          options={[
            { value: "write", label: t("quotes.write") },
            { value: "preview", label: t("quotes.preview") },
          ]}
        />
        {mode === "write" && (
          <div className="flex items-center gap-2">
            <Menu
              trigger={
                <Button size="sm" variant="secondary" icon="add">
                  {t("quotes.insertVariable")}
                </Button>
              }
              items={mentionVariables.map((v) => ({ label: t(variableKey(v)), onClick: () => insert(`{{${v}}}`) }))}
            />
            <Button
              size="sm"
              variant="secondary"
              icon="upload"
              loading={addImage.isPending}
              onClick={() => file.current?.click()}
            >
              {t("quotes.insertImage")}
            </Button>
            <input
              ref={file}
              type="file"
              accept={IMAGE_TYPES.join(",")}
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                if (f) void upload(f);
              }}
            />
          </div>
        )}
      </div>
      {mode === "write" ? (
        <Textarea
          ref={area}
          aria-label={t("quotes.content")}
          rows={18}
          className="font-mono text-callout"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={t("quotes.contentPlaceholder")}
        />
      ) : (
        <div className="min-h-64 rounded-lg border border-divider bg-surface p-5">
          <Markdown text={value} variables={variables} images={{ ...images, ...uploaded }} />
        </div>
      )}
      <p className="text-caption text-fg-muted">{t("quotes.contentHint", { example: "{{variable}}" })}</p>
    </div>
  );
}

function variableText(v: JsonValue | undefined): string | undefined {
  if (v === null || v === undefined || v === "") return undefined;
  if (typeof v === "object") {
    const parts = (Array.isArray(v) ? v : Object.values(v)).filter((x) => x !== null && x !== "");
    return parts.length ? parts.map(String).join("\n") : undefined;
  }
  return String(v);
}

const safeUrl = (url: string) => /^(https?:|mailto:|\/)/i.test(url);

/** Renders a version's text: Markdown with mentions replaced by their values and images resolved. */
export function Markdown({
  text,
  variables,
  images,
}: {
  text: string;
  variables: JsonObject | undefined;
  images: Record<string, string>;
}) {
  const t = useT();
  if (!text.trim()) return <p className="text-callout text-fg-subtle">{t("quotes.noContent")}</p>;

  const inline = (s: string, key: string): ReactNode[] => {
    const out: ReactNode[] = [];
    const re =
      /!\[([^\]]*)\]\(([^)\s]+)\)|\[([^\]]+)\]\(([^)\s]+)\)|\*\*([^*]+)\*\*|\*([^*]+)\*|_([^_]+)_|`([^`]+)`|\{\{\s*([a-z_]+)\s*\}\}/g;
    let last = 0;
    let n = 0;
    for (const m of s.matchAll(re)) {
      if (m.index > last) out.push(s.slice(last, m.index));
      const k = `${key}-${n++}`;
      if (m[2] !== undefined) {
        const src = m[2].startsWith("image:") ? images[m[2].slice(6)] : safeUrl(m[2]) ? m[2] : undefined;
        out.push(
          src ? (
            <img key={k} src={src} alt={m[1]} className="my-2 inline-block max-h-96 max-w-full rounded" />
          ) : (
            <span key={k} className="text-fg-subtle">
              [{m[1] || t("quotes.image")}]
            </span>
          ),
        );
      } else if (m[4] !== undefined) {
        out.push(
          safeUrl(m[4]) ? (
            <a key={k} href={m[4]} target="_blank" rel="noreferrer" className="text-accent-fg underline">
              {m[3]}
            </a>
          ) : (
            m[3]
          ),
        );
      } else if (m[5] !== undefined) out.push(<strong key={k}>{inline(m[5], k)}</strong>);
      else if (m[6] !== undefined || m[7] !== undefined) out.push(<em key={k}>{inline(m[6] ?? m[7], k)}</em>);
      else if (m[8] !== undefined)
        out.push(
          <code key={k} className="rounded bg-fill px-1 font-mono text-callout">
            {m[8]}
          </code>,
        );
      else if (m[9] !== undefined) {
        const name = m[9];
        if (name === "organization_logo") {
          const src = variableText(variables?.[name]);
          out.push(src ? <img key={k} src={src} alt="" className="inline-block max-h-16" /> : null);
        } else {
          const v = variableText(variables?.[name]);
          out.push(
            v ? (
              <span key={k} className="whitespace-pre-line">
                {v}
              </span>
            ) : (
              <span key={k} className="rounded bg-accent-subtle px-1 text-accent-fg">
                {t(variableKey(name))}
              </span>
            ),
          );
        }
      }
      last = m.index + m[0].length;
    }
    if (last < s.length) out.push(s.slice(last));
    return out;
  };

  const blocks: ReactNode[] = [];
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const k = `b${i}`;
    if (!line.trim()) {
      i++;
      continue;
    }
    const h = line.match(/^(#{1,3})\s+(.*)$/);
    if (h) {
      const cls = ["text-title-2 font-semibold", "text-title-3 font-semibold", "text-headline"][h[1].length - 1];
      const Tag = (["h2", "h3", "h4"] as const)[h[1].length - 1];
      blocks.push(
        <Tag key={k} className={`${cls} mt-2 text-fg`}>
          {inline(h[2], k)}
        </Tag>,
      );
      i++;
      continue;
    }
    if (/^(-{3,}|\*{3,})\s*$/.test(line)) {
      blocks.push(<hr key={k} className="border-divider" />);
      i++;
      continue;
    }
    if (/^[-*]\s+/.test(line) || /^\d+\.\s+/.test(line)) {
      const ordered = /^\d+\./.test(line);
      const items: string[] = [];
      while (i < lines.length && (ordered ? /^\d+\.\s+/ : /^[-*]\s+/).test(lines[i])) {
        items.push(lines[i].replace(/^([-*]|\d+\.)\s+/, ""));
        i++;
      }
      const List = ordered ? "ol" : "ul";
      blocks.push(
        <List key={k} className={`${ordered ? "list-decimal" : "list-disc"} flex flex-col gap-1 pl-6`}>
          {items.map((it, j) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: list items are positional
            <li key={j}>{inline(it, `${k}-${j}`)}</li>
          ))}
        </List>,
      );
      continue;
    }
    if (/^>\s?/.test(line)) {
      const quoted: string[] = [];
      while (i < lines.length && /^>\s?/.test(lines[i])) {
        quoted.push(lines[i].replace(/^>\s?/, ""));
        i++;
      }
      blocks.push(
        <blockquote key={k} className="border-l-2 border-divider pl-4 text-fg-muted">
          {inline(quoted.join(" "), k)}
        </blockquote>,
      );
      continue;
    }
    const para: string[] = [];
    while (i < lines.length && lines[i].trim() && !/^(#{1,3}\s|[-*]\s|\d+\.\s|>|-{3,}\s*$)/.test(lines[i])) {
      para.push(lines[i]);
      i++;
    }
    if (para.length === 0) {
      para.push(line);
      i++;
    }
    blocks.push(
      <p key={k}>
        {para.map((p, j) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: lines are positional
          <Fragment key={j}>
            {j > 0 && <br />}
            {inline(p, `${k}-${j}`)}
          </Fragment>
        ))}
      </p>,
    );
  }
  return <div className="flex flex-col gap-3 text-body text-fg">{blocks}</div>;
}
