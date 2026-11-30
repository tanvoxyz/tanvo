// The assistant's answers are Markdown. This renders the subset models
// write (paragraphs, headings, lists, tables, code, bold, italics and
// links) as React elements, never as HTML, so an answer cannot inject
// markup.
import type { ReactNode } from "react";

/** A block of an answer. */
export type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "paragraph"; text: string }
  | { kind: "list"; ordered: boolean; items: string[] }
  | { kind: "table"; header: string[]; rows: string[][] }
  | { kind: "code"; text: string };

const bullet = /^\s*[-*+]\s+(.*)$/;
const numbered = /^\s*\d+[.)]\s+(.*)$/;
const heading = /^(#{1,6})\s+(.*)$/;
const separator = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/;

function cells(line: string): string[] {
  let s = line.trim();
  if (s.startsWith("|")) s = s.slice(1);
  if (s.endsWith("|")) s = s.slice(0, -1);
  return s.split("|").map((c) => c.trim());
}

/** The blocks of text. */
export function parse(text: string): Block[] {
  const lines = text.replace(/\r\n?/g, "\n").split("\n");
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i] as string;
    if (line.trim() === "") {
      i++;
      continue;
    }
    if (line.trimStart().startsWith("```")) {
      const code: string[] = [];
      i++;
      while (i < lines.length && !(lines[i] as string).trimStart().startsWith("```")) code.push(lines[i++] as string);
      i++;
      out.push({ kind: "code", text: code.join("\n") });
      continue;
    }
    const h = heading.exec(line);
    if (h) {
      out.push({ kind: "heading", level: (h[1] as string).length, text: h[2] as string });
      i++;
      continue;
    }
    if (line.includes("|") && i + 1 < lines.length && separator.test(lines[i + 1] as string)) {
      const header = cells(line);
      const rows: string[][] = [];
      i += 2;
      while (i < lines.length && (lines[i] as string).includes("|") && (lines[i] as string).trim() !== "") {
        rows.push(cells(lines[i++] as string));
      }
      out.push({ kind: "table", header, rows });
      continue;
    }
    const ordered = numbered.test(line);
    if (ordered || bullet.test(line)) {
      const pattern = ordered ? numbered : bullet;
      const items: string[] = [];
      while (i < lines.length) {
        const m = pattern.exec(lines[i] as string);
        if (m) items.push(m[1] as string);
        else if ((lines[i] as string).startsWith("  ") && items.length > 0)
          items[items.length - 1] += ` ${(lines[i] as string).trim()}`;
        else break;
        i++;
      }
      out.push({ kind: "list", ordered, items });
      continue;
    }
    const para: string[] = [];
    while (i < lines.length) {
      const l = lines[i] as string;
      if (l.trim() === "" || heading.test(l) || bullet.test(l) || numbered.test(l) || l.trimStart().startsWith("```"))
        break;
      if (l.includes("|") && i + 1 < lines.length && separator.test(lines[i + 1] as string)) break;
      para.push(l.trim());
      i++;
    }
    out.push({ kind: "paragraph", text: para.join("\n") });
  }
  return out;
}

/** An inline span of text. */
export type Span =
  | { kind: "text"; text: string }
  | { kind: "code"; text: string }
  | { kind: "strong"; text: string }
  | { kind: "em"; text: string }
  | { kind: "link"; text: string; href: string };

const inline = /`([^`]+)`|\*\*([^*]+)\*\*|__([^_]+)__|\*([^*\s][^*]*)\*|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g;

/** The spans of a line of text. Links are kept only to http(s) URLs. */
export function spans(text: string): Span[] {
  const out: Span[] = [];
  let last = 0;
  for (const m of text.matchAll(inline)) {
    if (m.index > last) out.push({ kind: "text", text: text.slice(last, m.index) });
    if (m[1] !== undefined) out.push({ kind: "code", text: m[1] });
    else if (m[2] !== undefined || m[3] !== undefined) out.push({ kind: "strong", text: (m[2] ?? m[3]) as string });
    else if (m[4] !== undefined) out.push({ kind: "em", text: m[4] });
    else out.push({ kind: "link", text: m[5] as string, href: m[6] as string });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ kind: "text", text: text.slice(last) });
  return out;
}

function Inline({ text }: { text: string }) {
  return (
    <>
      {spans(text).map((s, i) => {
        const key = `${i}`;
        switch (s.kind) {
          case "code":
            return (
              <code key={key} className="rounded-xs bg-fill px-1 font-mono text-footnote">
                {s.text}
              </code>
            );
          case "strong":
            return (
              <strong key={key} className="font-semibold">
                {s.text}
              </strong>
            );
          case "em":
            return <em key={key}>{s.text}</em>;
          case "link":
            return (
              <a key={key} href={s.href} target="_blank" rel="noreferrer noopener" className="text-accent underline">
                {s.text}
              </a>
            );
          default:
            // Line breaks inside a paragraph are kept.
            return (
              <span key={key} className="whitespace-pre-line">
                {s.text}
              </span>
            );
        }
      })}
    </>
  );
}

const headings = ["text-title-3", "text-headline", "text-headline", "text-body font-semibold"];

/** Text written in Markdown. */
export function Markdown({ text }: { text: string }): ReactNode {
  return (
    <div className="flex flex-col gap-3 text-body text-fg">
      {parse(text).map((b, i) => {
        const key = `${b.kind}${i}`;
        switch (b.kind) {
          case "heading":
            return (
              <p key={key} className={headings[Math.min(b.level, 4) - 1]}>
                <Inline text={b.text} />
              </p>
            );
          case "list": {
            const List = b.ordered ? "ol" : "ul";
            return (
              <List key={key} className={b.ordered ? "list-decimal ps-5" : "list-disc ps-5"}>
                {b.items.map((item, j) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: list items are positional
                  <li key={j}>
                    <Inline text={item} />
                  </li>
                ))}
              </List>
            );
          }
          case "table":
            return (
              <div key={key} className="overflow-x-auto rounded-md border border-border">
                <table className="w-full text-callout">
                  <thead className="bg-fill text-fg-muted">
                    <tr>
                      {b.header.map((h, j) => (
                        // biome-ignore lint/suspicious/noArrayIndexKey: columns are positional
                        <th key={j} className="px-3 py-1.5 text-start font-medium">
                          <Inline text={h} />
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {b.rows.map((row, j) => (
                      // biome-ignore lint/suspicious/noArrayIndexKey: rows are positional
                      <tr key={j} className="border-border border-t">
                        {row.map((c, k) => (
                          // biome-ignore lint/suspicious/noArrayIndexKey: cells are positional
                          <td key={k} className="px-3 py-1.5 tabular-nums">
                            <Inline text={c} />
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            );
          case "code":
            return (
              <pre key={key} className="overflow-x-auto rounded-md bg-fill p-3 font-mono text-footnote">
                {b.text}
              </pre>
            );
          default:
            return (
              <p key={key}>
                <Inline text={b.text} />
              </p>
            );
        }
      })}
    </div>
  );
}
