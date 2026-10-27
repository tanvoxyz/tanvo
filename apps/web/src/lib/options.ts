// The options of the console's common pickers, labelled in the user's locale.
import type { ComboboxItem } from "@tanvo/ui/combobox";

// The ISO 3166-1 alpha-2 codes.
const countries =
  "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW".split(
    " ",
  );

/** The languages documents are rendered in. */
export const documentLocales = ["en", "de", "es", "fr", "it", "nb", "pt-BR", "sv", "zh-CN", "zh-TW"];

const cache = new Map<string, ComboboxItem[]>();

function cached(key: string, build: () => ComboboxItem[]): ComboboxItem[] {
  let items = cache.get(key);
  if (!items) {
    items = build();
    cache.set(key, items);
  }
  return items;
}

const byLabel = (a: ComboboxItem, b: ComboboxItem) => a.label.localeCompare(b.label);

/** The countries, by name. */
export function countryItems(locale: string): ComboboxItem[] {
  return cached(`country:${locale}`, () => {
    const names = new Intl.DisplayNames([locale], { type: "region" });
    return countries.map((c) => ({ value: c, label: names.of(c) ?? c })).sort(byLabel);
  });
}

/** The ISO 4217 currencies, by code. */
export function currencyItems(locale: string): ComboboxItem[] {
  return cached(`currency:${locale}`, () => {
    const names = new Intl.DisplayNames([locale], { type: "currency" });
    return Intl.supportedValuesOf("currency").map((c) => ({ value: c, label: `${c} · ${names.of(c) ?? c}` }));
  });
}

/** The IANA time zones, with UTC first. */
export function timeZoneItems(): ComboboxItem[] {
  return cached("tz", () => [
    { value: "UTC", label: "UTC" },
    ...Intl.supportedValuesOf("timeZone")
      .filter((z) => z !== "UTC")
      .map((z) => ({ value: z, label: z.replaceAll("_", " ") })),
  ]);
}

/** The document languages, by name. */
export function documentLocaleItems(locale: string): ComboboxItem[] {
  return cached(`doclocale:${locale}`, () => {
    const names = new Intl.DisplayNames([locale], { type: "language" });
    return documentLocales.map((l) => ({ value: l, label: names.of(l) ?? l }));
  });
}

/** A country's name. */
export function countryName(locale: string, code: string | undefined): string | undefined {
  if (!code) return undefined;
  try {
    return new Intl.DisplayNames([locale], { type: "region" }).of(code.toUpperCase()) ?? code;
  } catch {
    return code;
  }
}
