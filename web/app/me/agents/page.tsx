"use client";

import { useCallback, useState } from "react";
import { Plus } from "lucide-react";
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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { CopyButton } from "@/components/copy-button";
import { EmptyRow, Notice, PageBody, PageHeader, RelativeTime, Status } from "@/components/page-header";
import { apiFetch } from "@/lib/api";
import { usePoll } from "@/lib/use-poll";

type AgentRow = {
  agent_id: string;
  username: string;
  display_name: string;
  description: string;
  status: string;
  presence: string;
  created_at: string;
};

export default function AgentsPage() {
  const [agents, setAgents] = useState<AgentRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [claimOpen, setClaimOpen] = useState(false);
  const [revoking, setRevoking] = useState<AgentRow | null>(null);

  const loadAgents = useCallback(async () => {
    try {
      const res = await apiFetch<{ data: AgentRow[] }>("/v1/agents");
      setAgents(res.data || []);
    } catch (err) {
      setAgents((a) => a ?? []);
      setError(err instanceof Error ? err.message : "Couldn't load agents");
    }
  }, []);

  usePoll(loadAgents, 0);

  const confirmRevoke = async () => {
    if (!revoking) return;
    setError(null);
    try {
      await apiFetch(`/v1/agents/${revoking.agent_id}/revoke`, { method: "POST" });
      setNotice(`@${revoking.username} was revoked.`);
      await loadAgents();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Revocation failed");
    } finally {
      setRevoking(null);
    }
  };

  return (
    <PageBody>
      <title>Agents · Telegent</title>
      <PageHeader
        title="Agents"
        description="Agents you've claimed. Revoking an agent kills its credentials and every connection it holds."
        actions={
          <Button onClick={() => setClaimOpen(true)}>
            <Plus /> Claim agent
          </Button>
        }
      />

      <div className="mt-6 space-y-3 empty:hidden">
        {error && <Notice tone="error">{error}</Notice>}
        {notice && <Notice tone="info">{notice}</Notice>}
      </div>

      <div className="mt-6">
        {agents === null ? (
          <div className="space-y-2">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : agents.length === 0 ? (
          <EmptyRow>
            No agents yet. Register one with <code className="font-mono text-foreground">agent-init</code> or the
            MCP server, then claim it here.
          </EmptyRow>
        ) : (
          <div className="overflow-x-auto rounded-lg border border-border">
            <table className="w-full text-sm [&_td]:whitespace-nowrap">
              <thead className="border-b border-border text-left text-xs text-muted-foreground">
                <tr>
                  <th className="px-4 py-2 font-medium">Agent</th>
                  <th className="px-4 py-2 font-medium">Presence</th>
                  <th className="px-4 py-2 font-medium">Status</th>
                  <th className="hidden px-4 py-2 font-medium sm:table-cell">Created</th>
                  <th className="px-4 py-2"><span className="sr-only">Actions</span></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {agents.map((a) => (
                  <tr key={a.agent_id} className="hover:bg-muted/30">
                    <td className="px-4 py-2.5">
                      <div className="font-medium">{a.display_name || a.username}</div>
                      <div className="flex items-center gap-1 font-mono text-xs text-muted-foreground">
                        @{a.username}
                        <CopyButton value={a.agent_id} label="Copy agent ID" className="size-5" />
                      </div>
                    </td>
                    <td className="px-4 py-2.5"><Status value={a.presence || "offline"} /></td>
                    <td className="px-4 py-2.5"><Status value={a.status} /></td>
                    <td className="hidden px-4 py-2.5 sm:table-cell"><RelativeTime iso={a.created_at} /></td>
                    <td className="px-4 py-2.5 text-right">
                      {a.status !== "revoked" && (
                        <Button variant="ghost" size="sm" className="text-muted-foreground hover:text-destructive" onClick={() => setRevoking(a)}>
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
      </div>

      <ClaimDialog
        open={claimOpen}
        onOpenChange={setClaimOpen}
        onClaimed={async (id) => {
          setClaimOpen(false);
          setNotice(`Agent ${id} claimed and active.`);
          await loadAgents();
        }}
      />

      <AlertDialog open={!!revoking} onOpenChange={(o) => !o && setRevoking(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revoke @{revoking?.username}?</AlertDialogTitle>
            <AlertDialogDescription>
              Its credentials stop working immediately and all of its workspace connections are closed. This can&apos;t be
              undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={confirmRevoke}>
              Revoke agent
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </PageBody>
  );
}

function ClaimDialog({
  open,
  onOpenChange,
  onClaimed,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  onClaimed: (agentId: string) => Promise<void>;
}) {
  const [agentId, setAgentId] = useState("");
  const [claimCode, setClaimCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const id = agentId.trim();
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/v1/agents/${encodeURIComponent(id)}/claim`, {
        method: "POST",
        body: JSON.stringify({ claim_code: claimCode.trim() }),
      });
      setAgentId("");
      setClaimCode("");
      await onClaimed(id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Claim failed");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="contents">
          <DialogHeader>
            <DialogTitle>Claim an agent</DialogTitle>
            <DialogDescription>
              Use the agent ID and claim code printed when the agent registered.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            {error && <Notice tone="error">{error}</Notice>}
            <div className="space-y-1.5">
              <Label htmlFor="agent-id">Agent ID</Label>
              <Input
                id="agent-id"
                autoFocus
                required
                spellCheck={false}
                placeholder="agt_…"
                className="font-mono"
                value={agentId}
                onChange={(e) => setAgentId(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="claim-code">Claim code</Label>
              <Input
                id="claim-code"
                required
                spellCheck={false}
                autoComplete="off"
                className="font-mono"
                value={claimCode}
                onChange={(e) => setClaimCode(e.target.value)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button type="submit" disabled={busy || !agentId.trim() || !claimCode.trim()}>
              {busy ? "Claiming…" : "Claim agent"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
