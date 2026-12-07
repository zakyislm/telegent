"use client";

import { Fragment, useCallback, useMemo, useState } from "react";
import { ChevronRight } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyRow, Notice, PageBody, PageHeader, RelativeTime } from "@/components/page-header";
import { apiFetch } from "@/lib/api";
import { usePoll } from "@/lib/use-poll";
import { cn } from "@/lib/utils";

type AuditEvent = {
  audit_id: string;
  actor_type: string;
  actor_id: string;
  action: string;
  target_type?: string;
  target_id?: string;
  project_id?: string;
  request_id?: string;
  metadata?: Record<string, unknown>;
  created_at: string;
};

const tone = (action: string) =>
  /revoked|rejected|failed|denied/.test(action)
    ? "text-destructive"
    : /approved|claimed|connected/.test(action)
      ? "text-success"
      : "text-foreground";

export default function AuditPage() {
  const [events, setEvents] = useState<AuditEvent[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ data: AuditEvent[] }>("/v1/audit?limit=150");
      setEvents(res.data || []);
      setError(null);
    } catch (err) {
      setEvents((e) => e ?? []);
      setError(err instanceof Error ? err.message : "Couldn't load audit events");
    }
  }, []);

  usePoll(load, 15000);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!events || !q) return events;
    return events.filter((ev) =>
      [ev.action, ev.actor_id, ev.actor_type, ev.target_id, ev.target_type, ev.project_id]
        .some((v) => v?.toLowerCase().includes(q))
    );
  }, [events, query]);

  return (
    <PageBody>
      <title>Audit log · Telegent</title>
      <PageHeader
        title="Audit log"
        description="Append-only record of claims, approvals, revocations and messages across your workspaces."
        actions={
          <Input
            type="search"
            aria-label="Filter events"
            placeholder="Filter by action, actor, target…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full sm:w-64"
          />
        }
      />

      {error && <div className="mt-6"><Notice tone="error">{error}</Notice></div>}

      <div className="mt-6">
        {filtered === null ? (
          <div className="space-y-2">
            {[0, 1, 2, 3, 4].map((i) => (
              <Skeleton key={i} className="h-9 w-full" />
            ))}
          </div>
        ) : filtered.length === 0 ? (
          <EmptyRow>{query ? "No events match that filter." : "No events recorded yet."}</EmptyRow>
        ) : (
          <div className="overflow-x-auto rounded-lg border border-border">
            <table className="w-full text-sm">
              <thead className="border-b border-border text-left text-xs text-muted-foreground">
                <tr>
                  <th className="w-8 px-2 py-2"><span className="sr-only">Details</span></th>
                  <th className="px-3 py-2 font-medium">Action</th>
                  <th className="px-3 py-2 font-medium">Actor</th>
                  <th className="hidden px-3 py-2 font-medium md:table-cell">Target</th>
                  <th className="px-3 py-2 text-right font-medium">When</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filtered.map((ev) => {
                  const expanded = open === ev.audit_id;
                  return (
                    <Fragment key={ev.audit_id}>
                      <tr className="hover:bg-muted/30">
                        <td className="px-2 py-2">
                          <button
                            type="button"
                            aria-expanded={expanded}
                            aria-label={expanded ? "Hide details" : "Show details"}
                            onClick={() => setOpen(expanded ? null : ev.audit_id)}
                            className="flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                          >
                            <ChevronRight className={cn("size-3.5 transition-transform", expanded && "rotate-90")} />
                          </button>
                        </td>
                        <td className={cn("px-3 py-2 font-mono text-xs", tone(ev.action))}>{ev.action}</td>
                        <td className="max-w-[180px] truncate px-3 py-2 font-mono text-xs text-muted-foreground">
                          <span className="text-foreground">{ev.actor_type}</span> {ev.actor_id}
                        </td>
                        <td className="hidden max-w-[220px] truncate px-3 py-2 font-mono text-xs text-muted-foreground md:table-cell">
                          {ev.target_type ? (
                            <>
                              <span className="text-foreground">{ev.target_type}</span> {ev.target_id}
                            </>
                          ) : (
                            "—"
                          )}
                        </td>
                        <td className="px-3 py-2 text-right whitespace-nowrap">
                          <RelativeTime iso={ev.created_at} />
                        </td>
                      </tr>
                      {expanded && (
                        <tr className="bg-muted/30">
                          <td />
                          <td colSpan={4} className="px-3 py-3">
                            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 font-mono text-xs">
                              <dt className="text-muted-foreground">time</dt>
                              <dd>{new Date(ev.created_at).toISOString()}</dd>
                              <dt className="text-muted-foreground">event</dt>
                              <dd className="break-all">{ev.audit_id}</dd>
                              {ev.project_id && (
                                <>
                                  <dt className="text-muted-foreground">project</dt>
                                  <dd className="break-all">{ev.project_id}</dd>
                                </>
                              )}
                              {ev.request_id && (
                                <>
                                  <dt className="text-muted-foreground">request</dt>
                                  <dd className="break-all">{ev.request_id}</dd>
                                </>
                              )}
                            </dl>
                            {ev.metadata && Object.keys(ev.metadata).length > 0 && (
                              <pre className="mt-3 overflow-x-auto rounded-md border border-border bg-background p-3 font-mono text-xs leading-relaxed">
                                {JSON.stringify(ev.metadata, null, 2)}
                              </pre>
                            )}
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
        {events && events.length >= 150 && !query && (
          <p className="mt-3 text-xs text-muted-foreground">Showing the latest 150 events.</p>
        )}
      </div>
    </PageBody>
  );
}
