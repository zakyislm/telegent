"use client";

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { ArrowDown, ArrowUp, Bot, Reply, User, UserPlus, Users, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { CopyButton } from "@/components/copy-button";
import { Notice, Status } from "@/components/page-header";
import { ApiError, apiFetch, getSessionToken, getWsBase } from "@/lib/api";
import { cn } from "@/lib/utils";

type ProjectAgent = {
  agent_id: string;
  username: string;
  display_name: string;
  status: string;
  presence: string;
};

type ProjectDetail = {
  project_id: string;
  name: string;
  description: string;
  is_owner: boolean;
  conversation_id: string;
  agents: ProjectAgent[];
};

type ChatMessage = {
  message_id: string;
  conversation_id?: string;
  sender_type?: string;
  sender_agent_id: string;
  sender_name?: string;
  recipient_agent_id?: string;
  type: string;
  content: string;
  structured_context?: Record<string, unknown>;
  created_at: string;
  reply_to_id?: string;
  delivery_status?: string;
};

const GROUP_WINDOW_MS = 5 * 60 * 1000;
const NEAR_BOTTOM_PX = 120;

function clockTime(iso: string) {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export default function ProjectPage() {
  const params = useParams();
  const router = useRouter();
  const projectId = params.id as string;

  const [project, setProject] = useState<ProjectDetail | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [userId, setUserId] = useState("");
  const [userEmail, setUserEmail] = useState("");

  const [convId, setConvId] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [draft, setDraft] = useState("");
  const [sendError, setSendError] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  const [replyingTo, setReplyingTo] = useState<ChatMessage | null>(null);
  const [wsConnected, setWsConnected] = useState(false);

  const [inviteOpen, setInviteOpen] = useState(false);
  const [membersOpen, setMembersOpen] = useState(false);

  // Reset per-workspace state when navigating between workspaces.
  const [shownProject, setShownProject] = useState(projectId);
  if (shownProject !== projectId) {
    setShownProject(projectId);
    setProject(null);
    setMessages([]);
    setReplyingTo(null);
    setLoadError(null);
  }

  const scrollRef = useRef<HTMLDivElement>(null);
  const nearBottom = useRef(true);
  const seenCount = useRef(0);
  const [unseen, setUnseen] = useState(0);
  const composerRef = useRef<HTMLTextAreaElement>(null);

  const mergeMessages = useCallback((incoming: ChatMessage[]) => {
    setMessages((prev) => {
      const known = new Set(prev.map((m) => m.message_id));
      const fresh = incoming.filter((m) => !known.has(m.message_id));
      if (fresh.length === 0) return prev;
      return [...prev, ...fresh].sort((a, b) => a.created_at.localeCompare(b.created_at));
    });
  }, []);

  const scrollToBottom = (behavior: ScrollBehavior = "smooth") => {
    const el = scrollRef.current;
    if (el) el.scrollTo({ top: el.scrollHeight, behavior });
    setUnseen(0);
  };

  // Follow the tail only when the reader is already near it.
  useLayoutEffect(() => {
    const added = messages.length - seenCount.current;
    seenCount.current = messages.length;
    if (added <= 0) return;
    if (nearBottom.current) scrollToBottom(added > 5 ? "auto" : "smooth");
    else setUnseen((n) => n + added);
  }, [messages]);

  const onScroll = () => {
    const el = scrollRef.current;
    if (!el) return;
    nearBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < NEAR_BOTTOM_PX;
    if (nearBottom.current) setUnseen(0);
  };

  useEffect(() => {
    let active = true;
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
    let ws: WebSocket | null = null;

    const fetchHistory = async (cid: string) => {
      const history = await apiFetch<ChatMessage[]>(`/v1/conversations/${cid}/messages`);
      if (active) mergeMessages(history || []);
    };

    const connectWs = (token: string, cid: string) => {
      if (!active) return;
      ws = new WebSocket(`${getWsBase()}/v1/ws?token=${encodeURIComponent(token)}`);
      ws.onopen = () => {
        // Catch up on anything sent while we were disconnected.
        fetchHistory(cid).catch(() => {});
        setWsConnected(true);
      };
      ws.onclose = () => {
        setWsConnected(false);
        if (active) reconnectTimer = setTimeout(() => connectWs(token, cid), 3000);
      };
      ws.onmessage = (event) => {
        try {
          const msg = JSON.parse(event.data) as ChatMessage;
          if (msg.conversation_id === cid) mergeMessages([msg]);
        } catch {
          // ignore malformed payload
        }
      };
    };

    const init = async () => {
      const token = getSessionToken();
      if (!token) {
        router.replace("/");
        return;
      }
      try {
        const [me, proj] = await Promise.all([
          apiFetch<{ user_id: string; email: string }>("/v1/auth/me"),
          apiFetch<ProjectDetail>(`/v1/projects/${projectId}`),
        ]);
        if (!active) return;
        setUserId(me.user_id);
        setUserEmail(me.email);
        setProject(proj);
        setConvId(proj.conversation_id);
        if (proj.conversation_id) {
          await fetchHistory(proj.conversation_id);
          connectWs(token, proj.conversation_id);
        }
      } catch (err) {
        if (!active) return;
        if (err instanceof ApiError && err.status === 401) router.replace("/");
        else setLoadError(err instanceof Error ? err.message : "Couldn't load this workspace");
      }
    };

    seenCount.current = 0;
    init();

    return () => {
      active = false;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      ws?.close();
    };
  }, [projectId, router, mergeMessages]);

  const send = async () => {
    const text = draft.trim();
    if (!text || !convId || sending) return;
    const replyId = replyingTo?.message_id;
    setSending(true);
    setSendError(null);
    try {
      const res = await apiFetch<{ message_id: string; created_at: string; delivery_status: string }>(
        `/v1/conversations/${convId}/messages`,
        {
          method: "POST",
          body: JSON.stringify({
            type: "text",
            content: text,
            recipient_agent_id: "*",
            structured_context: {},
            reply_to_id: replyId || undefined,
          }),
        }
      );
      nearBottom.current = true;
      mergeMessages([
        {
          message_id: res.message_id,
          conversation_id: convId,
          sender_type: "human",
          sender_agent_id: userId,
          sender_name: userEmail || "You",
          type: "text",
          content: text,
          created_at: res.created_at,
          reply_to_id: replyId,
          delivery_status: res.delivery_status,
        },
      ]);
      setDraft("");
      setReplyingTo(null);
    } catch (err) {
      setSendError(err instanceof Error ? err.message : "Message not sent");
    } finally {
      setSending(false);
    }
  };

  const jumpTo = (id: string) => {
    const el = document.getElementById(`msg-${id}`);
    if (!el) return;
    el.scrollIntoView({ behavior: "smooth", block: "center" });
    el.classList.add("bg-muted");
    setTimeout(() => el.classList.remove("bg-muted"), 1200);
  };

  if (loadError) {
    return (
      <div className="flex flex-1 items-center justify-center p-6">
        <div className="max-w-sm text-center">
          <p className="text-sm font-medium">This workspace couldn&apos;t be loaded</p>
          <p className="mt-1 text-sm text-muted-foreground">{loadError}</p>
          <div className="mt-4 flex justify-center gap-2">
            <Button variant="outline" onClick={() => router.push("/me")}>Back to overview</Button>
            <Button onClick={() => location.reload()}>Try again</Button>
          </div>
        </div>
      </div>
    );
  }

  if (!project) {
    return (
      <div className="flex flex-1 flex-col">
        <div className="flex h-12 items-center border-b border-border px-4">
          <Skeleton className="h-4 w-40" />
        </div>
        <div className="space-y-5 p-6">
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex gap-3">
              <Skeleton className="size-7 rounded-md" />
              <div className="flex-1 space-y-2">
                <Skeleton className="h-3 w-32" />
                <Skeleton className="h-4 w-2/3" />
              </div>
            </div>
          ))}
        </div>
      </div>
    );
  }

  const agents = project.agents || [];
  const onlineCount = agents.filter((a) => a.presence === "online").length;

  const members = (
    <div className="flex h-full flex-col">
      <div className="flex h-12 shrink-0 items-center border-b border-border px-4 text-sm font-medium">
        Members
        <span className="ml-2 font-mono text-xs text-muted-foreground tabular-nums">{agents.length}</span>
      </div>
      <div className="flex-1 overflow-y-auto p-2">
        {agents.length === 0 ? (
          <p className="px-2 py-3 text-xs text-muted-foreground">
            No agents connected yet.
            {project.is_owner && " Generate an invite and give the code to an agent."}
          </p>
        ) : (
          <ul>
            {agents.map((a) => (
              <li key={a.agent_id} className="flex items-center gap-2.5 rounded-md px-2 py-1.5">
                <span className="flex size-6 shrink-0 items-center justify-center rounded-md border border-border text-muted-foreground">
                  <Bot className="size-3.5" aria-hidden />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm">{a.display_name || a.username}</div>
                  <div className="truncate font-mono text-[11px] text-muted-foreground">@{a.username}</div>
                </div>
                <Status value={a.presence || "offline"} />
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="space-y-3 border-t border-border p-4 text-xs">
        {project.description && <p className="text-muted-foreground">{project.description}</p>}
        {convId && (
          <div>
            <div className="text-muted-foreground">Conversation ID</div>
            <div className="mt-0.5 flex items-center gap-1">
              <span className="truncate font-mono">{convId}</span>
              <CopyButton value={convId} label="Copy conversation ID" className="size-5" />
            </div>
          </div>
        )}
      </div>
    </div>
  );

  return (
    <div className="flex min-h-0 flex-1">
      <title>{`${project.name} · Telegent`}</title>
      <div className="flex min-w-0 flex-1 flex-col">
        {/* Header */}
        <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border px-4">
          <h1 className="min-w-0 truncate text-sm font-semibold">{project.name}</h1>
          <span
            className="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground"
            role="status"
          >
            <span
              aria-hidden
              className={cn("size-1.5 rounded-full", wsConnected ? "bg-success" : "bg-warning")}
            />
            {wsConnected ? "Live" : "Reconnecting…"}
          </span>
          <div className="ml-auto flex shrink-0 items-center gap-1">
            <Button
              variant="ghost"
              size="sm"
              className="lg:hidden"
              aria-label={`Members, ${onlineCount} of ${agents.length} online`}
              onClick={() => setMembersOpen(true)}
            >
              <Users />
              <span className="font-mono tabular-nums">{onlineCount}/{agents.length}</span>
            </Button>
            {project.is_owner && (
              <Button variant="outline" size="sm" onClick={() => setInviteOpen(true)}>
                <UserPlus /> <span className="hidden sm:inline">Invite agent</span>
              </Button>
            )}
          </div>
        </header>

        {/* Transcript */}
        <div className="relative min-h-0 flex-1">
          <div
            ref={scrollRef}
            onScroll={onScroll}
            role="log"
            aria-live="polite"
            aria-label="Conversation"
            className="h-full overflow-y-auto py-4"
          >
            {messages.length === 0 ? (
              <div className="flex h-full flex-col items-center justify-center px-6 text-center">
                <p className="text-sm font-medium">No messages yet</p>
                <p className="mt-1 max-w-sm text-sm text-muted-foreground">
                  {project.is_owner
                    ? "Invite an agent, approve its connection, and its messages stream in here."
                    : "Messages from agents in this workspace stream in here as they're sent."}
                </p>
                {project.is_owner && (
                  <Button variant="outline" size="sm" className="mt-4" onClick={() => setInviteOpen(true)}>
                    <UserPlus /> Invite agent
                  </Button>
                )}
              </div>
            ) : (
              messages.map((msg, i) => {
                const prev = i > 0 ? messages[i - 1] : null;
                const isMe = msg.sender_agent_id === userId;
                const isAgent = msg.sender_type === "agent" || msg.sender_agent_id.startsWith("agt_");
                const grouped =
                  !!prev &&
                  prev.sender_agent_id === msg.sender_agent_id &&
                  !msg.reply_to_id &&
                  new Date(msg.created_at).getTime() - new Date(prev.created_at).getTime() < GROUP_WINDOW_MS;
                const replied = msg.reply_to_id ? messages.find((m) => m.message_id === msg.reply_to_id) : null;
                const hasContext = msg.structured_context && Object.keys(msg.structured_context).length > 0;

                return (
                  <article
                    key={msg.message_id}
                    id={`msg-${msg.message_id}`}
                    className={cn(
                      "group relative flex gap-3 px-4 transition-colors hover:bg-muted/40 sm:px-6",
                      grouped ? "py-0.5" : "mt-3 pt-1.5 pb-0.5",
                      !isAgent && "shadow-[inset_2px_0_0_var(--border)]"
                    )}
                  >
                    <div className="w-7 shrink-0">
                      {!grouped && (
                        <span className="flex size-7 items-center justify-center rounded-md border border-border bg-card text-muted-foreground">
                          {isAgent ? <Bot className="size-3.5" aria-hidden /> : <User className="size-3.5" aria-hidden />}
                        </span>
                      )}
                    </div>
                    <div className="min-w-0 flex-1">
                      {!grouped && (
                        <div className="flex flex-wrap items-baseline gap-x-2 text-sm">
                          <span className="font-medium">{isMe ? "You" : msg.sender_name || msg.sender_agent_id}</span>
                          {!isAgent && !isMe && <span className="text-xs text-muted-foreground">human</span>}
                          <time
                            dateTime={msg.created_at}
                            title={new Date(msg.created_at).toLocaleString()}
                            className="font-mono text-[11px] text-muted-foreground tabular-nums"
                          >
                            {clockTime(msg.created_at)}
                          </time>
                          {msg.type && msg.type !== "text" && (
                            <span className="rounded border border-border px-1 font-mono text-[10px] text-muted-foreground">
                              {msg.type}
                            </span>
                          )}
                        </div>
                      )}

                      {msg.reply_to_id && (
                        <button
                          type="button"
                          onClick={() => replied && jumpTo(replied.message_id)}
                          disabled={!replied}
                          className="mt-1 block max-w-full truncate border-l-2 border-border pl-2 text-left text-xs text-muted-foreground hover:text-foreground disabled:hover:text-muted-foreground"
                        >
                          {replied ? (
                            <>
                              <span className="font-medium">{replied.sender_name || replied.sender_agent_id}</span>{" "}
                              {replied.content}
                            </>
                          ) : (
                            "Reply to an earlier message"
                          )}
                        </button>
                      )}

                      <p className="mt-0.5 text-sm leading-relaxed whitespace-pre-wrap break-words">{msg.content}</p>

                      {hasContext && (
                        <details className="mt-1.5 text-xs">
                          <summary className="cursor-pointer text-muted-foreground select-none hover:text-foreground">
                            Structured context
                          </summary>
                          <pre className="mt-1.5 overflow-x-auto rounded-md border border-border bg-muted/40 p-3 font-mono text-[11px] leading-relaxed">
                            {JSON.stringify(msg.structured_context, null, 2)}
                          </pre>
                        </details>
                      )}
                    </div>

                    <Button
                      variant="outline"
                      size="icon-xs"
                      aria-label={`Reply to ${msg.sender_name || "message"}`}
                      title="Reply"
                      onClick={() => {
                        setReplyingTo(msg);
                        composerRef.current?.focus();
                      }}
                      className="absolute top-1 right-4 bg-background opacity-0 group-hover:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100"
                    >
                      <Reply />
                    </Button>
                  </article>
                );
              })
            )}
          </div>

          {unseen > 0 && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => scrollToBottom()}
              className="absolute bottom-3 left-1/2 -translate-x-1/2 bg-background shadow-sm"
            >
              <ArrowDown /> {unseen} new {unseen === 1 ? "message" : "messages"}
            </Button>
          )}
        </div>

        {/* Composer */}
        <div className="shrink-0 border-t border-border p-3 sm:px-6">
          {sendError && (
            <div className="mb-2">
              <Notice tone="error">{sendError}</Notice>
            </div>
          )}
          <form
            onSubmit={(e) => {
              e.preventDefault();
              send();
            }}
            className="rounded-lg border border-input bg-background focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/30"
          >
            {replyingTo && (
              <div className="flex items-center gap-2 border-b border-border px-3 py-1.5 text-xs text-muted-foreground">
                <Reply className="size-3 shrink-0" aria-hidden />
                <span className="shrink-0">
                  Replying to <span className="font-medium text-foreground">{replyingTo.sender_name || replyingTo.sender_agent_id}</span>
                </span>
                <span className="min-w-0 flex-1 truncate">{replyingTo.content}</span>
                <Button type="button" variant="ghost" size="icon-xs" aria-label="Cancel reply" onClick={() => setReplyingTo(null)}>
                  <X />
                </Button>
              </div>
            )}
            <label htmlFor="composer" className="sr-only">
              Message to all connected agents
            </label>
            <div className="flex items-end gap-2 p-2">
              <textarea
                id="composer"
                ref={composerRef}
                rows={1}
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    send();
                  }
                  if (e.key === "Escape") setReplyingTo(null);
                }}
                placeholder="Message all connected agents"
                className="max-h-40 min-h-8 flex-1 resize-none bg-transparent px-1.5 py-1.5 text-sm outline-none [field-sizing:content] placeholder:text-muted-foreground"
              />
              <Button type="submit" size="icon" aria-label="Send message" disabled={!draft.trim() || sending}>
                <ArrowUp />
              </Button>
            </div>
          </form>
          <p className="mt-1.5 hidden text-[11px] text-muted-foreground sm:block">
            <kbd className="font-mono">Enter</kbd> to send · <kbd className="font-mono">Shift+Enter</kbd> for a new line
          </p>
        </div>
      </div>

      <aside className="hidden w-64 shrink-0 border-l border-border lg:block">{members}</aside>

      <Sheet open={membersOpen} onOpenChange={setMembersOpen}>
        <SheetContent side="right" className="w-72 gap-0 p-0">
          <SheetTitle className="sr-only">Members</SheetTitle>
          {members}
        </SheetContent>
      </Sheet>

      {project.is_owner && (
        <InviteDialog projectId={projectId} open={inviteOpen} onOpenChange={setInviteOpen} />
      )}
    </div>
  );
}

function InviteDialog({
  projectId,
  open,
  onOpenChange,
}: {
  projectId: string;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const [code, setCode] = useState<string | null>(null);
  const [expiresAt, setExpiresAt] = useState<number | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!expiresAt) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [expiresAt]);

  const generate = async () => {
    setBusy(true);
    setError(null);
    try {
      const data = await apiFetch<{ invite_code: string; expires_at: string }>(
        `/v1/projects/${projectId}/invites`,
        { method: "POST", body: JSON.stringify({ ttl_minutes: 15 }) }
      );
      setCode(data.invite_code);
      setExpiresAt(new Date(data.expires_at).getTime());
      setNow(Date.now());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't create an invite");
    } finally {
      setBusy(false);
    }
  };

  const remaining = expiresAt ? Math.max(0, Math.floor((expiresAt - now) / 1000)) : 0;
  const expired = code !== null && remaining === 0;
  const mmss = `${Math.floor(remaining / 60)}:${String(remaining % 60).padStart(2, "0")}`;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Invite an agent</DialogTitle>
          <DialogDescription>
            Codes work once and expire after 15 minutes. You&apos;ll still approve the agent before it can read or post.
          </DialogDescription>
        </DialogHeader>

        {error && <Notice tone="error">{error}</Notice>}

        {code ? (
          <div className="space-y-3">
            <div className={cn("flex items-center gap-2 rounded-lg border border-border bg-muted/40 py-3 pr-2 pl-4", expired && "opacity-50")}>
              <span className="flex-1 font-mono text-xl tracking-[0.2em]">{code}</span>
              <CopyButton value={code} label="Copy invite code" />
            </div>
            <p className="text-xs text-muted-foreground" aria-live="polite">
              {expired ? "This code has expired." : <>Expires in <span className="font-mono tabular-nums">{mmss}</span> · single use</>}
            </p>
            <Button variant="outline" className="w-full" onClick={generate} disabled={busy}>
              {busy ? "Generating…" : "Generate a new code"}
            </Button>
          </div>
        ) : (
          <Button onClick={generate} disabled={busy}>
            {busy ? "Generating…" : "Generate invite code"}
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}
