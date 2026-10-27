import { describe, expect, test } from "vitest";
import { type Args, formatMessage } from "./i18n.tsx";

describe("formatMessage", () => {
  const tests: { name: string; locale: string; text: string; args: Args; want: string }[] = [
    { name: "text", locale: "en", text: "Customers", args: {}, want: "Customers" },
    { name: "argument", locale: "en", text: "Welcome back, {name}", args: { name: "Ada" }, want: "Welcome back, Ada" },
    { name: "missing argument", locale: "en", text: "Hi {name}", args: {}, want: "Hi {name}" },
    {
      name: "plural one",
      locale: "en",
      text: "{count, plural, one {# day} other {# days}}",
      args: { count: 1 },
      want: "1 day",
    },
    {
      name: "plural other",
      locale: "en",
      text: "{count, plural, one {# day} other {# days}}",
      args: { count: 30 },
      want: "30 days",
    },
    {
      name: "plural with text around",
      locale: "en",
      text: "Due in {count, plural, one {# day} other {# days}} for {name}",
      args: { count: 2, name: "Globex" },
      want: "Due in 2 days for Globex",
    },
    {
      name: "chinese plural",
      locale: "zh-Hans",
      text: "{count, plural, other {# 天}}",
      args: { count: 1 },
      want: "1 天",
    },
  ];
  for (const tt of tests)
    test(tt.name, () => {
      const got = formatMessage(tt.locale, tt.text, tt.args);
      expect(got, `got = ${got}, want = ${tt.want}`).toBe(tt.want);
    });
});
