import { describe, expect, it } from "vitest";
import { parse, spans } from "./-markdown.tsx";

describe("parse", () => {
  it.each([
    [
      "paragraphs",
      "One\ntwo\n\nThree",
      [
        { kind: "paragraph", text: "One\ntwo" },
        { kind: "paragraph", text: "Three" },
      ],
    ],
    ["heading", "## MRR", [{ kind: "heading", level: 2, text: "MRR" }]],
    [
      "lists",
      "- a\n- b\n  more\n1. x\n2) y",
      [
        { kind: "list", ordered: false, items: ["a", "b more"] },
        { kind: "list", ordered: true, items: ["x", "y"] },
      ],
    ],
    [
      "table",
      "Totals:\n| Plan | MRR |\n|---|--:|\n| Pro | 1,200 |\n| Team | 300 |\n\nDone.",
      [
        { kind: "paragraph", text: "Totals:" },
        {
          kind: "table",
          header: ["Plan", "MRR"],
          rows: [
            ["Pro", "1,200"],
            ["Team", "300"],
          ],
        },
        { kind: "paragraph", text: "Done." },
      ],
    ],
    ["code", '```json\n{"a": 1}\n```', [{ kind: "code", text: '{"a": 1}' }]],
    ["no separator, no table", "a | b\nc | d", [{ kind: "paragraph", text: "a | b\nc | d" }]],
  ])("%s", (_, text, want) => {
    expect(parse(text)).toEqual(want);
  });
});

describe("spans", () => {
  it("splits code, bold, italics and links", () => {
    expect(spans("Use `list_invoices` for **overdue** *now* [docs](https://tanvo.dev/x).")).toEqual([
      { kind: "text", text: "Use " },
      { kind: "code", text: "list_invoices" },
      { kind: "text", text: " for " },
      { kind: "strong", text: "overdue" },
      { kind: "text", text: " " },
      { kind: "em", text: "now" },
      { kind: "text", text: " " },
      { kind: "link", text: "docs", href: "https://tanvo.dev/x" },
      { kind: "text", text: "." },
    ]);
  });

  it("keeps links to other schemes as text", () => {
    expect(spans("[x](javascript:alert(1))")).toEqual([{ kind: "text", text: "[x](javascript:alert(1))" }]);
  });
});
