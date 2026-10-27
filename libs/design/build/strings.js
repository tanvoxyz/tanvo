// Reads the strings of strings/, checks them and parses them into messages
// the emitters convert into each platform's format.
//
// strings/<locale>/<area>.json holds the strings of one area of the
// clients (nav, customers, invoices…), each key starting with the area's
// name, so that areas are written apart. A message is ICU MessageFormat
// limited to what every platform's format can express: text, {name}
// arguments, and at most one top-level {count, plural, ...} using # for
// the count.
import { readdirSync, readFileSync } from "node:fs";
import { parse, TYPE } from "@formatjs/icu-messageformat-parser";

export const SOURCE_LOCALE = "en";
const PLURAL_FORMS = ["zero", "one", "two", "few", "many", "other"];

// Parts are strings (text), { arg } and { count: true } for #.
function parts(elements, key, inPlural) {
  return elements.map((el) => {
    switch (el.type) {
      case TYPE.literal:
        return el.value;
      case TYPE.argument:
        return { arg: el.value };
      case TYPE.pound:
        if (!inPlural) throw new Error(`${key}: # outside a plural`);
        return { count: true };
      default:
        throw new Error(`${key}: unsupported ICU element ${JSON.stringify(el)}`);
    }
  });
}

// parseMessage turns an ICU message into { plural, before, forms, after },
// plural being the count's argument name, or { parts } for a message
// without a plural.
export function parseMessage(key, text) {
  const elements = parse(text, { requiresOtherClause: true });
  const plurals = elements.filter((el) => el.type === TYPE.plural);
  if (plurals.length === 0) return { parts: parts(elements, key, false) };
  if (plurals.length > 1) throw new Error(`${key}: more than one plural`);
  const at = elements.indexOf(plurals[0]);
  const pl = plurals[0];
  if (pl.pluralType !== "cardinal" || pl.offset) throw new Error(`${key}: only cardinal plurals without offset`);
  const forms = {};
  for (const [form, opt] of Object.entries(pl.options)) {
    if (!PLURAL_FORMS.includes(form)) throw new Error(`${key}: plural form ${form}; use the CLDR categories`);
    forms[form] = parts(opt.value, key, true);
  }
  return {
    plural: pl.value,
    before: parts(elements.slice(0, at), key, false),
    forms,
    after: parts(elements.slice(at + 1), key, false),
  };
}

// The arguments of a message in order of first appearance, the count first.
export function argsOf(msg) {
  const names = msg.plural ? [msg.plural] : [];
  const visit = (ps) => {
    for (const p of ps) if (p.arg && !names.includes(p.arg)) names.push(p.arg);
  };
  if (msg.parts) visit(msg.parts);
  else {
    visit(msg.before);
    for (const f of Object.values(msg.forms)) visit(f);
    visit(msg.after);
  }
  return names;
}

// The strings of a locale's directory, merged, with the area of each key checked.
function readLocale(locale) {
  const out = {};
  for (const file of readdirSync(`strings/${locale}`).sort()) {
    if (!file.endsWith(".json")) continue;
    const area = file.replace(/\.json$/, "");
    const content = JSON.parse(readFileSync(`strings/${locale}/${file}`, "utf8"));
    delete content.$comment;
    for (const [key, value] of Object.entries(content)) {
      if (!key.startsWith(`${area}.`)) throw new Error(`${locale}/${file}: ${key} does not start with ${area}.`);
      if (key in out) throw new Error(`${locale}: ${key} twice`);
      out[key] = value;
    }
  }
  return out;
}

export function readStrings() {
  const source = readLocale(SOURCE_LOCALE);
  const locales = [SOURCE_LOCALE];
  const texts = { [SOURCE_LOCALE]: Object.fromEntries(Object.entries(source).map(([k, v]) => [k, v.message])) };
  for (const dir of readdirSync("strings", { withFileTypes: true })
    .filter((d) => d.isDirectory())
    .map((d) => d.name)
    .sort()) {
    if (dir === SOURCE_LOCALE) continue;
    locales.push(dir);
    texts[dir] = readLocale(dir);
  }

  const entries = Object.entries(source).map(([key, v]) => {
    if (!/^[a-z][a-zA-Z]*(\.[a-zA-Z0-9]+)+$/.test(key)) throw new Error(`${key}: keys are dotted camelCase`);
    if (typeof v.message !== "string") throw new Error(`${key}: no message`);
    if (!v.description) throw new Error(`${key}: no description`);
    return { key, description: v.description };
  });

  const messages = {};
  const failures = [];
  for (const locale of locales) {
    const categories = new Intl.PluralRules(locale).resolvedOptions().pluralCategories;
    messages[locale] = {};
    for (const key of Object.keys(texts[locale])) {
      if (!(key in source)) failures.push(`${locale}: ${key} is not in ${SOURCE_LOCALE}`);
    }
    for (const { key } of entries) {
      const text = texts[locale][key];
      if (typeof text !== "string") {
        failures.push(`${locale}: ${key} missing`);
        continue;
      }
      try {
        const msg = parseMessage(key, text);
        const want = argsOf(parseMessage(key, texts[SOURCE_LOCALE][key])).sort().join();
        if (argsOf(msg).sort().join() !== want)
          failures.push(`${locale}: ${key} has arguments ${argsOf(msg)}, want ${want}`);
        if (msg.plural) {
          for (const c of categories) if (!(c in msg.forms)) failures.push(`${locale}: ${key} lacks plural form ${c}`);
          for (const f of Object.keys(msg.forms)) {
            if (!categories.includes(f))
              failures.push(`${locale}: ${key} has plural form ${f}, which ${locale} does not use`);
          }
        }
        messages[locale][key] = { text, ...msg };
      } catch (err) {
        failures.push(`${locale}: ${err.message}`);
      }
    }
  }
  if (failures.length) throw new Error(`strings:\n${failures.join("\n")}`);
  return { locales, entries, messages };
}
