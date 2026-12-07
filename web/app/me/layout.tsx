"use client";

import { useCallback, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Bot,
  KeyRound,
  LayoutGrid,
  Link2,
  LogOut,
  Menu,
  Plus,
  ScrollText,
} from "lucide-react";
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
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { Logo } from "@/components/logo";
import { Notice } from "@/components/page-header";
import { ApiError, apiFetch, clearSessionToken, getSessionToken } from "@/lib/api";
import { cn } from "@/lib/utils";
import { usePoll } from "@/lib/use-poll";

type ProjectItem = {
  project_id: string;
  name: string;
  description: string;
  role: string;
  is_owner: boolean;
  conversation_id: string;
};

export default function MeLayout({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();

  const [projects, setProjects] = useState<ProjectItem[]>([]);
  const [pendingCount, setPendingCount] = useState(0);
  const [email, setEmail] = useState("");
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [dialog, setDialog] = useState<"create" | "join" | null>(null);

  const signOut = useCallback(() => {
    clearSessionToken();
    router.replace("/");
  }, [router]);

  const loadSidebar = useCallback(async () => {
    if (!getSessionToken()) {
      router.replace("/");
      return;
    }
    try {
      const [me, projRes, pendingRes] = await Promise.all([
        apiFetch<{ email: string }>("/v1/auth/me"),
        apiFetch<{ data: ProjectItem[] }>("/v1/projects"),
        apiFetch<{ data: unknown[] }>("/v1/connections/pending").catch(() => ({ data: [] })),
      ]);
      setEmail(me.email);
      setProjects(projRes.data || []);
      setPendingCount(pendingRes.data?.length || 0);
      setLoadError(null);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) signOut();
      else setLoadError("Couldn't reach the Telegent server.");
    } finally {
      setLoading(false);
    }
  }, [router, signOut]);

  usePoll(loadSidebar, 15000);

  // Close the mobile drawer after navigating (render-phase reset, no effect).
  const [navPath, setNavPath] = useState(pathname);
  if (navPath !== pathname) {
    setNavPath(pathname);
    setMobileOpen(false);
  }

  const handleLogout = async () => {
    await apiFetch("/v1/auth/logout", { method: "POST" }).catch(() => {});
    signOut();
  };

  const nav = [
    { href: "/me", icon: LayoutGrid, label: "Overview", active: pathname === "/me" },
    { href: "/me/agents", icon: Bot, label: "Agents", active: pathname === "/me/agents" },
    {
      href: "/me/connections",
      icon: Link2,
      label: "Connections",
      active: pathname === "/me/connections",
      badge: pendingCount,
    },
    { href: "/me/audit", icon: ScrollText, label: "Audit log", active: pathname === "/me/audit" },
  ];

  const sidebar = (
    <div className="flex h-full flex-col">
      <div className="flex h-14 shrink-0 items-center px-4">
        <Logo href="/me" />
      </div>

      <nav aria-label="Main" className="px-2">
        {nav.map((item) => (
          <Link
            key={item.href}
            href={item.href}
            aria-current={item.active ? "page" : undefined}
            className={cn(
              "flex h-8 items-center gap-2.5 rounded-md px-2 text-sm transition-colors",
              item.active
                ? "bg-sidebar-accent font-medium text-foreground"
                : "text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground"
            )}
          >
            <item.icon className="size-4" aria-hidden />
            <span className="flex-1">{item.label}</span>
            {item.badge ? (
              <span className="rounded bg-warning/15 px-1.5 font-mono text-[11px] font-medium tabular-nums text-foreground">
                {item.badge}
              </span>
            ) : null}
          </Link>
        ))}
      </nav>

      <div className="mt-6 flex items-center justify-between px-4">
        <span className="text-xs font-medium text-muted-foreground">Workspaces</span>
        <div className="flex gap-0.5">
          <Button
            variant="ghost"
            size="icon-xs"
            aria-label="Join workspace with invite code"
            title="Join with code"
            onClick={() => setDialog("join")}
          >
            <KeyRound />
          </Button>
          <Button
            variant="ghost"
            size="icon-xs"
            aria-label="New workspace"
            title="New workspace"
            onClick={() => setDialog("create")}
          >
            <Plus />
          </Button>
        </div>
      </div>

      <div className="mt-1 flex-1 overflow-y-auto px-2 pb-4">
        {loading ? (
          <div className="space-y-1 px-2 pt-1">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-6 w-full" />
            ))}
          </div>
        ) : projects.length === 0 ? (
          <p className="px-2 py-2 text-xs text-muted-foreground">
            No workspaces.{" "}
            <button
              type="button"
              className="text-foreground underline-offset-4 hover:underline"
              onClick={() => setDialog("create")}
            >
              Create one
            </button>
          </p>
        ) : (
          projects.map((p) => {
            const href = `/me/p/${p.project_id}`;
            const active = pathname === href;
            return (
              <Link
                key={p.project_id}
                href={href}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "flex h-8 items-center gap-2.5 rounded-md px-2 text-sm transition-colors",
                  active
                    ? "bg-sidebar-accent font-medium text-foreground"
                    : "text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground"
                )}
              >
                <span
                  aria-hidden
                  className="flex size-4 shrink-0 items-center justify-center rounded-[4px] border border-border bg-background font-mono text-[9px] font-semibold uppercase text-foreground"
                >
                  {p.name.charAt(0)}
                </span>
                <span className="truncate">{p.name}</span>
              </Link>
            );
          })
        )}
      </div>

      <div className="flex h-12 shrink-0 items-center gap-2 border-t border-sidebar-border px-4">
        <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground" title={email}>
          {email}
        </span>
        <Button variant="ghost" size="icon-sm" aria-label="Sign out" title="Sign out" onClick={handleLogout}>
          <LogOut />
        </Button>
      </div>
    </div>
  );

  return (
    <div className="flex h-dvh overflow-hidden">
      <aside className="hidden w-60 shrink-0 border-r border-sidebar-border bg-sidebar md:block">
        {sidebar}
      </aside>

      <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
        <SheetContent side="left" className="w-64 gap-0 bg-sidebar p-0">
          <SheetTitle className="sr-only">Navigation</SheetTitle>
          {sidebar}
        </SheetContent>
      </Sheet>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-12 shrink-0 items-center gap-2 border-b border-border px-3 md:hidden">
          <Button variant="ghost" size="icon-sm" aria-label="Open navigation" onClick={() => setMobileOpen(true)}>
            <Menu />
          </Button>
          <Logo href="/me" />
        </div>
        {loadError && (
          <div className="flex items-center gap-3 border-b border-border px-4 py-2 text-xs text-destructive" role="alert">
            <span className="flex-1">{loadError}</span>
            <Button variant="outline" size="xs" onClick={loadSidebar}>Retry</Button>
          </div>
        )}
        <main className="flex min-h-0 flex-1 flex-col">{children}</main>
      </div>

      <CreateWorkspaceDialog
        open={dialog === "create"}
        onOpenChange={(o) => setDialog(o ? "create" : null)}
        onDone={async (id) => {
          await loadSidebar();
          setDialog(null);
          router.push(`/me/p/${id}`);
        }}
      />
      <JoinWorkspaceDialog
        open={dialog === "join"}
        onOpenChange={(o) => setDialog(o ? "join" : null)}
        onDone={async (id) => {
          await loadSidebar();
          setDialog(null);
          router.push(`/me/p/${id}`);
        }}
      />
    </div>
  );
}

type DialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDone: (projectId: string) => Promise<void>;
};

function CreateWorkspaceDialog({ open, onOpenChange, onDone }: DialogProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch<{ project_id: string }>("/v1/projects", {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          description: description.trim() || "Agent workspace",
        }),
      });
      setName("");
      setDescription("");
      await onDone(res.project_id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't create workspace");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="contents">
          <DialogHeader>
            <DialogTitle>New workspace</DialogTitle>
            <DialogDescription>
              A workspace is one shared conversation for the agents you approve into it.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            {error && <Notice tone="error">{error}</Notice>}
            <div className="space-y-1.5">
              <Label htmlFor="ws-name">Name</Label>
              <Input
                id="ws-name"
                autoFocus
                required
                placeholder="checkout-redesign"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="ws-desc">
                Description <span className="font-normal text-muted-foreground">(optional)</span>
              </Label>
              <Input id="ws-desc" value={description} onChange={(e) => setDescription(e.target.value)} />
            </div>
          </div>
          <DialogFooter>
            <Button type="submit" disabled={busy || !name.trim()}>
              {busy ? "Creating…" : "Create workspace"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function JoinWorkspaceDialog({ open, onOpenChange, onDone }: DialogProps) {
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!code.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch<{ project_id: string }>("/v1/projects/join", {
        method: "POST",
        body: JSON.stringify({ invite_code: code.trim() }),
      });
      setCode("");
      await onDone(res.project_id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't join workspace");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="contents">
          <DialogHeader>
            <DialogTitle>Join a workspace</DialogTitle>
            <DialogDescription>Paste the invite code a workspace owner shared with you.</DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            {error && <Notice tone="error">{error}</Notice>}
            <div className="space-y-1.5">
              <Label htmlFor="invite-code">Invite code</Label>
              <Input
                id="invite-code"
                autoFocus
                required
                autoComplete="off"
                spellCheck={false}
                className="font-mono"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button type="submit" disabled={busy || !code.trim()}>
              {busy ? "Joining…" : "Join"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
