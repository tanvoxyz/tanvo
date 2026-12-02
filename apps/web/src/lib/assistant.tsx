// The state of the assistant's side panel: whether it is open and the
// conversation it shows. Like the developers panel it is kept per browser
// tab in sessionStorage, so that navigating leaves the panel as it is.
import { useHotkey } from "@tanvo/ui/command";
import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";

const stateKey = "tanvo.assistant";

type Saved = { org: string; open: boolean; c?: string };

/** The assistant panel's state and its controls. */
export type AssistantPanelState = {
  open: boolean;
  /** The conversation shown; a new one when undefined. */
  conversation: string | undefined;
  toggle: () => void;
  close: () => void;
  /** Opens the panel on a conversation, a new one when undefined. */
  show: (conversation?: string) => void;
  setConversation: (id: string | undefined) => void;
};

const Context = createContext<AssistantPanelState | null>(null);

/** Keeps the assistant panel of an organization; ⌘J or Ctrl+J opens and closes it. */
export function AssistantProvider({ org, children }: { org: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const [conversation, setConversation] = useState<string>();
  const [restored, setRestored] = useState(false);

  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(stateKey) ?? "null") as Saved | null;
      setOpen(!!saved && saved.org === org && saved.open);
      setConversation(saved && saved.org === org ? saved.c : undefined);
    } catch {}
    setRestored(true);
  }, [org]);

  useEffect(() => {
    if (!restored) return;
    try {
      sessionStorage.setItem(stateKey, JSON.stringify({ org, open, c: conversation } satisfies Saved));
    } catch {}
  }, [restored, org, open, conversation]);

  const toggle = useCallback(() => setOpen((o) => !o), []);
  useHotkey("j", toggle);

  const value = useMemo<AssistantPanelState>(
    () => ({
      open,
      conversation,
      toggle,
      close: () => setOpen(false),
      show: (c) => {
        setConversation(c);
        setOpen(true);
      },
      setConversation,
    }),
    [open, conversation, toggle],
  );
  return <Context.Provider value={value}>{children}</Context.Provider>;
}

/** The assistant panel's state. */
export function useAssistantPanel(): AssistantPanelState {
  const v = useContext(Context);
  if (!v) throw new Error("useAssistantPanel outside AssistantProvider");
  return v;
}
