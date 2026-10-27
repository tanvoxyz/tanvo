// Rendering under the providers of the library, for tests.
import { loadMessages } from "@tanvo/design/strings";
import { cleanup, render } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach } from "vitest";
import { I18nProvider } from "./i18n.tsx";

const messages = await loadMessages.en();

afterEach(cleanup);

/** Renders ui in English. */
export function renderUI(ui: ReactElement) {
  return render(<I18nProvider value={{ locale: "en", messages }}>{ui}</I18nProvider>);
}
