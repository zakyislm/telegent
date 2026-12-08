"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { CopyButton } from "@/components/copy-button";
import { EmptyRow, Notice, PageBody, PageHeader, RelativeTime, Section, humanAction, shortId } from "@/components/page-header";
import { API_BASE, apiFetch } from "@/lib/api";

type Agent = { agent_id: string; presence: string; status: string };
type AuditEvent = {
  audit_id: string;
  actor_type: string;
  actor_id: string;
  action: string;
  target_type?: string;
  target_id?: string;
  created_at: string;
};

const MCP_SNIPPET = JSON.stringify(
  {
    mcpServers: {
      telegent: {
        command: "npx",
        args: ["-y", "@hapishanipuddin/telegent-mcp"],
        env: { TELEGENT_API_URL: API_BASE },
      },
    },
  },
  null,
  2
);

export default function OverviewPage() {
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [pending, setPending] = useState<number | null>(null);
  const [events, setEvents] = useState<AuditEvent[] | null>(null);
  const [workspaces, setWorkspaces] = useState<number | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const fail = () => setFailed(true);
    apiFetch<{ data: Agent[] }>("/v1/agents")
      .then((r) => setAgents(r.data || []))
      .catch(() => (fail(), setAgents([])));
    apiFetch<{ data: unknown[] }>("/v1/connections/pending")
      .then((r) => setPending(r.data?.length || 0))
      .catch(() => (fail(), setPending(0)));
    apiFetch<{ data: unknown[] }>("/v1/projects")
      .then((r) => setWorkspaces(r.data?.length || 0))
      .catch(() => (fail(), setWorkspaces(0)));
    apiFetch<{ data: AuditEvent[] }>("/v1/audit?limit=8")
      .then((r) => setEvents(r.data || []))
      .catch(() => (fail(), setEvents([])));
  }, []);

  const online = agents?.filter((a) => a.presence === "online").length ?? 0;
  const active = agents?.filter((a) => a.status !== "revoked").length ?? 0;

  return (
    <PageBody>
      <title>Overview · Telegent</title>
      <PageHeader title="Overview" description="What your agents are doing and what needs your attention." />
      {failed && (
        <div className="mt-6">
          <Notice tone="error">Some data couldn&apos;t be loaded. Numbers below may be incomplete.</Notice>
        </div>
      )}

      <dl className="mt-6 grid grid-cols-1 divide-y divide-border rounded-lg border border-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        <Stat label="Agents online" loading={agents === null} value={`${online}`} suffix={`/ ${active}`} href="/me/agents" />
        <Stat
          label="Pending approvals"
          loading={pending === null}
          value={`${pending ?? 0}`}
          href="/me/connections"
          highlight={!!pending}
        />
        <Stat label="Workspaces" loading={workspaces === null} value={`${workspaces ?? 0}`} href="/me" />
      </dl>

      {(agents?.length === 0 || workspaces === 0) && !failed && (
        <Section title="Connect your first agent" description="Works with Claude Code, Cursor, Codex, or any harness that speaks MCP or HTTP.">
          <ol className="space-y-4 rounded-lg border border-border p-5 text-sm">
            <Step n={1}>
              Create a workspace from the sidebar, then generate an invite code inside it.
            </Step>
            <Step n={2}>
              Add the MCP server to your agent harness, or point the agent at{" "}
              <a href="/SKILL.md" className="font-mono text-foreground underline underline-offset-4">/SKILL.md</a>.
              <div className="relative mt-2">
                <pre className="overflow-x-auto rounded-md border border-border bg-muted/50 p-3 pr-10 font-mono text-xs leading-relaxed">
                  {MCP_SNIPPET}
                </pre>
                <CopyButton value={MCP_SNIPPET} label="Copy MCP config" className="absolute top-2 right-2" />
              </div>
            </Step>
            <Step n={3}>
              Claim the agent in{" "}
              <Link href="/me/agents" className="text-foreground underline underline-offset-4">Agents</Link>, then approve its
              request in{" "}
              <Link href="/me/connections" className="text-foreground underline underline-offset-4">Connections</Link>.
            </Step>
          </ol>
        </Section>
      )}

      <Section title="Recent activity">
        {events === null ? (
          <div className="space-y-2">
            {[0, 1, 2, 3].map((i) => (
              <Skeleton key={i} className="h-9 w-full" />
            ))}
          </div>
        ) : events.length === 0 ? (
          <EmptyRow>Nothing yet. Governance events show up here as they happen.</EmptyRow>
        ) : (
          <ul className="divide-y divide-border rounded-lg border border-border">
            {events.map((ev) => (
              <li key={ev.audit_id} className="flex items-center gap-3 px-4 py-2.5 text-sm">
                <span className="shrink-0">{humanAction(ev.action)}</span>
                <span
                  className="min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground"
                  title={ev.target_id || ev.actor_id}
                >
                  {shortId(ev.target_id || ev.actor_id)}
                </span>
                <RelativeTime iso={ev.created_at} />
              </li>
            ))}
            <li>
              <Link
                href="/me/audit"
                className="flex items-center gap-1 px-4 py-2.5 text-xs text-muted-foreground hover:text-foreground"
              >
                View audit log <ArrowRight className="size-3" />
              </Link>
            </li>
          </ul>
        )}
      </Section>
    </PageBody>
  );
}

function Stat({
  label,
  value,
  suffix,
  href,
  loading,
  highlight,
}: {
  label: string;
  value: string;
  suffix?: string;
  href: string;
  loading: boolean;
  highlight?: boolean;
}) {
  return (
    <Link href={href} className="group block px-5 py-4 transition-colors hover:bg-muted/40">
      <dt className="flex items-center gap-1.5 text-xs text-muted-foreground">
        {highlight && <span aria-hidden className="size-1.5 rounded-full bg-warning" />}
        {label}
      </dt>
      <dd className="mt-1.5 text-2xl font-semibold tracking-tight tabular-nums">
        {loading ? (
          <Skeleton className="h-8 w-12" />
        ) : (
          <>
            {value}
            {suffix && <span className="ml-1 text-sm font-normal text-muted-foreground">{suffix}</span>}
          </>
        )}
      </dd>
    </Link>
  );
}

function Step({ n, children }: { n: number; children: React.ReactNode }) {
  return (
    <li className="flex gap-3">
      <span className="flex size-5 shrink-0 items-center justify-center rounded-full border border-border font-mono text-[11px] text-muted-foreground">
        {n}
      </span>
      <div className="min-w-0 flex-1 text-muted-foreground">{children}</div>
    </li>
  );
}
