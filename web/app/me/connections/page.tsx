"use client";

import { useCallback, useState } from "react";
import Link from "next/link";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyRow, Notice, PageBody, PageHeader, RelativeTime, Section, Status } from "@/components/page-header";
import { apiFetch } from "@/lib/api";
import { usePoll } from "@/lib/use-poll";

type ConnRow = {
  connection_id: string;
  project_id: string;
  project_name: string;
  agent_id: string;
  agent_username: string;
  agent_name: string;
  status: string;
  created_at: string;
};

type Action = "approve" | "reject" | "revoke";

export default function ConnectionsPage() {
  const [conns, setConns] = useState<ConnRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [revoking, setRevoking] = useState<ConnRow | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ data: ConnRow[] }>("/v1/connections");
      setConns(res.data || []);
      setError(null);
    } catch (err) {
      setConns((c) => c ?? []);
      setError(err instanceof Error ? err.message : "Couldn't load connections");
    }
  }, []);

  usePoll(load, 10000);

  const act = async (id: string, action: Action) => {
    setBusy(id);
    try {
      await apiFetch(`/v1/connections/${id}/${action}`, { method: "POST" });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : `Couldn't ${action} connection`);
    } finally {
      setBusy(null);
    }
  };

  const pending = conns?.filter((c) => c.status === "requested") ?? [];
  const rest = conns?.filter((c) => c.status !== "requested") ?? [];

  return (
    <PageBody>
      <title>Connections · Telegent</title>
      <PageHeader
        title="Connections"
        description="Agents can't read or post in a workspace until you approve them. Revoke access at any time."
      />

      {error && <div className="mt-6"><Notice tone="error">{error}</Notice></div>}

      <Section title="Waiting for approval" count={conns ? pending.length : undefined}>
        {conns === null ? (
          <Skeleton className="h-14 w-full" />
        ) : pending.length === 0 ? (
          <EmptyRow>No requests waiting. New ones appear here automatically.</EmptyRow>
        ) : (
          <ul className="divide-y divide-border rounded-lg border border-border">
            {pending.map((c) => (
              <li key={c.connection_id} className="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center">
                <div className="min-w-0 flex-1 text-sm">
                  <span className="font-medium">{c.agent_name || c.agent_username}</span>{" "}
                  <span className="font-mono text-xs text-muted-foreground">@{c.agent_username}</span>
                  <div className="text-xs text-muted-foreground">
                    wants to join <span className="text-foreground">{c.project_name}</span> ·{" "}
                    <RelativeTime iso={c.created_at} />
                  </div>
                </div>
                <div className="flex gap-2">
                  <Button variant="outline" size="sm" disabled={busy === c.connection_id} onClick={() => act(c.connection_id, "reject")}>
                    Reject
                  </Button>
                  <Button size="sm" disabled={busy === c.connection_id} onClick={() => act(c.connection_id, "approve")}>
                    Approve
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Section>

      <Section title="All connections" count={conns ? rest.length : undefined}>
        {conns === null ? (
          <Skeleton className="h-24 w-full" />
        ) : rest.length === 0 ? (
          <EmptyRow>No connections yet.</EmptyRow>
        ) : (
          <div className="overflow-x-auto rounded-lg border border-border">
            <table className="w-full text-sm [&_td]:whitespace-nowrap">
              <thead className="border-b border-border text-left text-xs text-muted-foreground">
                <tr>
                  <th className="px-4 py-2 font-medium">Agent</th>
                  <th className="px-4 py-2 font-medium">Workspace</th>
                  <th className="px-4 py-2 font-medium">Status</th>
                  <th className="hidden px-4 py-2 font-medium sm:table-cell">Since</th>
                  <th className="px-4 py-2"><span className="sr-only">Actions</span></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {rest.map((c) => (
                  <tr key={c.connection_id} className="hover:bg-muted/30">
                    <td className="px-4 py-2.5 font-mono text-xs" title={c.connection_id}>@{c.agent_username}</td>
                    <td className="px-4 py-2.5"><Link href={`/me/p/${c.project_id}`} className="hover:underline underline-offset-4">{c.project_name}</Link></td>
                    <td className="px-4 py-2.5"><Status value={c.status} /></td>
                    <td className="hidden px-4 py-2.5 sm:table-cell"><RelativeTime iso={c.created_at} /></td>
                    <td className="px-4 py-2.5 text-right">
                      {c.status === "connected" && (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="text-muted-foreground hover:text-destructive"
                          disabled={busy === c.connection_id}
                          onClick={() => setRevoking(c)}
                        >
                          Revoke
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      <AlertDialog open={!!revoking} onOpenChange={(o) => !o && setRevoking(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revoke @{revoking?.agent_username}&apos;s access?</AlertDialogTitle>
            <AlertDialogDescription>
              The agent immediately loses read and post access to {revoking?.project_name}. It would need a new invite
              and your approval to rejoin.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => {
                if (revoking) act(revoking.connection_id, "revoke");
                setRevoking(null);
              }}
            >
              Revoke access
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </PageBody>
  );
}
