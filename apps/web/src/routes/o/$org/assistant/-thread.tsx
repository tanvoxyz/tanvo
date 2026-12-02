// The assistant's conversation thread, shared by its page and the side
// panel: the messages, the answer streaming as the assistant calls the API,
// and the box to write the next message in.
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useMutation, useQuery, useTransport } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import {
  AssistantService,
  type Message,
  Role,
  type ToolCall,
  type ToolResult,
} from "@tanvo/proto/tanvo/assistant/v1/assistant_pb";
import { Button } from "@tanvo/ui/button";
import { Switch } from "@tanvo/ui/checkbox";
import { cx } from "@tanvo/ui/cx";
import { Confirm } from "@tanvo/ui/dialog";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Textarea } from "@tanvo/ui/input";
import { Menu } from "@tanvo/ui/menu";
import { Spinner } from "@tanvo/ui/spinner";
import { toast } from "@tanvo/ui/toast";
import { type FormEvent, type KeyboardEvent, useEffect, useMemo, useRef, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { errorMessage, isCode } from "~/lib/query.ts";
import { Markdown } from "./-markdown.tsx";

/** The header that lets the assistant call the RPCs that change data. */
const writesHeader = "x-tanvo-assistant-writes";

/** Whether err says the assistant service is not there. */
export function isUnavailable(err: unknown): boolean {
  return isCode(err, Code.Unavailable) || isCode(err, Code.Unimplemented);
}

/** What is streaming: the messages saved so far and the text of the next one. */
type Live = { messages: Message[]; draft: string; results: Map<string, ToolResult> };

const idle: Live = { messages: [], draft: "", results: new Map() };

/**
 * A conversation, or a new one without id. page, the console page the
 * member is on, goes with each message as its context; compact fits a
 * side panel.
 */
export function Thread({
  id,
  onCreated,
  onDeleted,
  page,
  compact,
}: {
  id: string | undefined;
  onCreated: (id: string) => void;
  onDeleted: () => void;
  page?: string | (() => string);
  compact?: boolean;
}) {
  const t = useT();
  const transport = useTransport();
  const queryClient = useQueryClient();
  const client = useMemo(() => createClient(AssistantService, transport), [transport]);
  const thread = useQuery(AssistantService.method.getConversation, { id: id ?? "" }, { enabled: !!id });
  const remove = useMutation(AssistantService.method.deleteConversation);
  const [live, setLive] = useState<Live>(idle);
  const [streaming, setStreaming] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [text, setText] = useState("");
  const [writes, setWrites] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const abort = useRef<AbortController | null>(null);
  const end = useRef<HTMLDivElement>(null);

  // A conversation left while it answers stops answering.
  useEffect(() => () => abort.current?.abort(), []);

  const saved = thread.data?.messages ?? [];
  const messages = useMemo(() => {
    const seen = new Set(saved.map((m) => m.id));
    return [...saved, ...live.messages.filter((m) => !seen.has(m.id))];
  }, [saved, live.messages]);
  const results = useMemo(() => {
    const out = new Map(live.results);
    for (const m of messages) if (m.toolResult) out.set(m.toolResult.toolCallId, m.toolResult);
    return out;
  }, [messages, live.results]);

  // While it answers, the newest text stays in view.
  useEffect(() => {
    if (streaming) end.current?.scrollIntoView({ block: "end" });
  });

  const send = async (e?: FormEvent) => {
    e?.preventDefault();
    const message = text.trim();
    if (!message || streaming) return;
    const controller = new AbortController();
    abort.current = controller;
    setText("");
    setFailure(undefined);
    setLive(idle);
    setStreaming(true);
    let created: string | undefined;
    try {
      const stream = client.sendMessage(
        { conversationId: id ?? "", text: message, page: (typeof page === "function" ? page() : page) ?? "" },
        { signal: controller.signal, headers: writes ? { [writesHeader]: "1" } : undefined },
      );
      for await (const res of stream) {
        const ev = res.event;
        switch (ev.case) {
          case "conversation":
            if (!id) created = ev.value.id;
            break;
          case "textDelta":
            setLive((l) => ({ ...l, draft: l.draft + ev.value }));
            break;
          case "toolResult":
            setLive((l) => ({ ...l, results: new Map(l.results).set(ev.value.toolCallId, ev.value) }));
            break;
          case "message":
            setLive((l) => ({
              ...l,
              messages: [...l.messages, ev.value],
              draft: ev.value.role === Role.ASSISTANT ? "" : l.draft,
            }));
            break;
        }
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        setFailure(
          isCode(err, Code.FailedPrecondition)
            ? t("assistant.busy")
            : isUnavailable(err)
              ? t("assistant.unavailableHint")
              : errorMessage(err),
        );
        if (!created && err instanceof ConnectError) setText(message);
      }
    } finally {
      abort.current = null;
      await queryClient.invalidateQueries();
      setStreaming(false);
      setLive(idle);
      if (created) onCreated(created);
    }
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void send();
    }
  };

  const conversation = thread.data?.conversation;
  return (
    <section
      aria-label={conversation?.name ?? t("assistant.newConversation")}
      className={cx("flex min-w-0 flex-col", compact && "min-h-full")}
    >
      {conversation && (
        <div className="flex items-center justify-between gap-2 border-b border-divider pb-3">
          <h2 className="truncate font-medium">{conversation.name}</h2>
          <Menu
            trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("assistant.options")} />}
            items={[{ label: t("common.delete"), icon: "delete", danger: true, onClick: () => setConfirming(true) }]}
          />
        </div>
      )}
      {thread.error && <QueryError error={thread.error} retry={() => thread.refetch()} className="mx-0 mt-4" />}
      <ol className={cx("flex flex-col gap-6 py-6", compact && "flex-1")}>
        {messages.length === 0 && !streaming && !thread.isLoading && (
          <li>
            <EmptyState
              compact={compact}
              icon="sparkle"
              title={t("assistant.emptyTitle")}
              description={t(compact ? "assistant.panelEmptyHint" : "assistant.emptyHint")}
            />
          </li>
        )}
        {messages.map((m) => (
          <MessageItem key={m.id} message={m} results={results} streaming={streaming} conversationId={id} />
        ))}
        {streaming && (
          <li className="flex flex-col gap-2">
            {live.draft ? (
              <Markdown text={live.draft} />
            ) : (
              <span className="flex items-center gap-2 text-sm text-fg-muted" role="status">
                <Spinner />
                {t("assistant.working")}
              </span>
            )}
          </li>
        )}
      </ol>
      {failure && (
        <Callout tone="danger" className="mb-4">
          {failure}
        </Callout>
      )}
      <div ref={end} />
      <form
        onSubmit={send}
        className="sticky bottom-0 flex flex-col gap-2 border-t border-divider bg-background/90 py-3 backdrop-blur"
      >
        <Textarea
          aria-label={t("assistant.message")}
          placeholder={t("assistant.placeholder")}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKeyDown}
          rows={2}
          maxLength={8000}
        />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Switch
            label={t("assistant.allowChanges")}
            description={compact ? undefined : t("assistant.allowChangesHint")}
            checked={writes}
            onCheckedChange={setWrites}
            disabled={streaming}
          />
          {streaming ? (
            <Button icon="stop" onClick={() => abort.current?.abort()}>
              {t("assistant.stop")}
            </Button>
          ) : (
            <Button type="submit" variant="primary" icon="send" disabled={!text.trim()}>
              {t("assistant.send")}
            </Button>
          )}
        </div>
      </form>
      {id && (
        <Confirm
          open={confirming}
          onOpenChange={setConfirming}
          title={t("assistant.deleteTitle")}
          description={t("assistant.deleteHint")}
          confirmLabel={t("common.delete")}
          danger
          onConfirm={async () => {
            await remove.mutateAsync({ id });
            await queryClient.invalidateQueries();
            toast(t("assistant.deleted"), { type: "success" });
            onDeleted();
          }}
        />
      )}
    </section>
  );
}

/** One message: the member's text, or the assistant's answer and the tools it called. */
function MessageItem({
  message,
  results,
  streaming,
  conversationId,
}: {
  message: Message;
  results: Map<string, ToolResult>;
  streaming: boolean;
  conversationId: string | undefined;
}) {
  switch (message.role) {
    case Role.USER:
      return (
        <li className="flex justify-end">
          <p className="max-w-[85%] rounded-lg bg-fill px-3 py-2 text-sm whitespace-pre-wrap">{message.text}</p>
        </li>
      );
    case Role.ASSISTANT:
      return (
        <li className="flex flex-col gap-2">
          {message.toolCalls.map((call) => (
            <ToolStep
              key={call.id}
              call={call}
              result={results.get(call.id)}
              running={streaming}
              conversationId={conversationId}
            />
          ))}
          {message.text && <Markdown text={message.text} />}
          {message.error && (
            <Callout tone="danger" className="mt-1">
              {message.error}
            </Callout>
          )}
        </li>
      );
    default:
      // Tool results are shown with their calls.
      return null;
  }
}

/** A tool's call, as a line that opens on its arguments and result. */
function ToolStep({
  call,
  result,
  running,
  conversationId,
}: {
  call: ToolCall;
  result: ToolResult | undefined;
  running: boolean;
  conversationId: string | undefined;
}) {
  const t = useT();
  const args = useMemo(() => parseArgs(call.arguments), [call.arguments]);
  const label =
    call.name === "find_tools"
      ? t("assistant.searched", { query: String(args.query ?? "") })
      : call.name === "describe_tool"
        ? t("assistant.described", { name: String(args.name ?? "") })
        : t("assistant.called", { name: call.name });
  const state = result ? (result.isError ? "failed" : "done") : running ? "running" : "done";
  return (
    <details className="group rounded-md border border-divider text-sm">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-1.5 text-fg-muted">
        {state === "running" ? (
          <Spinner label={t("assistant.running")} className="shrink-0" />
        ) : (
          <Icon
            name={state === "failed" ? "warning" : "terminal"}
            className={cx("shrink-0", state === "failed" && "text-danger")}
          />
        )}
        <span className="min-w-0 flex-1 truncate">{label}</span>
        {state === "failed" && <span className="text-xs text-danger">{t("assistant.failed")}</span>}
        <Icon name="chevronDown" className="shrink-0 transition-transform group-open:rotate-180" />
      </summary>
      <div className="flex flex-col gap-3 border-t border-divider px-3 py-2">
        <Snippet title={t("assistant.arguments")} text={pretty(call.arguments)} />
        {result && <Snippet title={t("assistant.result")} text={pretty(result.content)} />}
        {result?.exportable && conversationId && <ExportButton conversationId={conversationId} toolCallId={call.id} />}
      </div>
    </details>
  );
}

function Snippet({ title, text }: { title: string; text: string }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="text-xs font-medium text-fg-subtle">{title}</span>
      <pre className="max-h-72 overflow-auto rounded bg-fill px-2 py-1.5 font-mono text-xs">{text}</pre>
    </div>
  );
}

/** Exports a tool's result to CSV and opens the file. */
function ExportButton({ conversationId, toolCallId }: { conversationId: string; toolCallId: string }) {
  const t = useT();
  const exportResult = useMutation(AssistantService.method.exportResult);
  return (
    <div>
      <Button
        size="sm"
        icon="download"
        loading={exportResult.isPending}
        onClick={async () => {
          const res = await exportResult.mutateAsync({ conversationId, toolCallId });
          window.open(res.fileUrl, "_blank", "noopener");
          toast(t("assistant.exported", { count: Number(res.rowCount) }), {
            type: "success",
            description: [res.truncated && t("assistant.exportTruncated"), t("assistant.exportExpires")]
              .filter(Boolean)
              .join(" "),
          });
        }}
      >
        {t("assistant.export")}
      </Button>
    </div>
  );
}

function parseArgs(raw: string): Record<string, unknown> {
  try {
    const v: unknown = JSON.parse(raw);
    return v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

/** The text indented when it is JSON. */
function pretty(text: string): string {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return text;
  }
}
