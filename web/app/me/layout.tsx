"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Skeleton } from "@/components/ui/skeleton";
import { PlusCircle, Search, LogOut } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger, DialogFooter } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";

export default function MeLayout({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const [projects, setProjects] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  
  // Dialog States
  const [createName, setCreateName] = useState("");
  const [isCreating, setIsCreating] = useState(false);
  const [inviteCode, setInviteCode] = useState("");
  const [isJoining, setIsJoining] = useState(false);

  const getCookie = (name: string) => {
    const value = `; ${document.cookie}`;
    const parts = value.split(`; ${name}=`);
    if (parts.length === 2) return parts.pop()?.split(';').shift();
    return null;
  };

  const fetchProjects = async () => {
    try {
      const token = getCookie("telegent_session");
      if (!token) {
        router.push("/");
        return;
      }
      const res = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/projects`, {
        headers: { "Authorization": `Bearer ${token}` }
      });
      if (res.ok) {
        const json = await res.json();
        setProjects(json.data || []);
      }
    } catch (err) {
      console.error(err);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchProjects();
  }, []);

  const handleCreate = async () => {
    setIsCreating(true);
    const token = getCookie("telegent_session");
    try {
      const res = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/projects`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`
        },
        body: JSON.stringify({ name: createName, description: "Workspace" })
      });
      if (res.ok) {
        const json = await res.json();
        await fetchProjects();
        setCreateName("");
        router.push(`/me/p/${json.project_id}`);
      }
    } catch (err) {
      console.error(err);
    }
    setIsCreating(false);
  };

  const handleJoin = async () => {
    setIsJoining(true);
    const token = getCookie("telegent_session");
    try {
      const res = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/projects/join`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`
        },
        body: JSON.stringify({ invite_code: inviteCode })
      });
      if (res.ok) {
        const json = await res.json();
        await fetchProjects();
        setInviteCode("");
        router.push(`/me/p/${json.project_id}`);
      }
    } catch (err) {
      console.error(err);
    }
    setIsJoining(false);
  };

  const logout = () => {
    document.cookie = "telegent_session=; path=/; max-age=0";
    router.push("/");
  };

  return (
    <div className="flex h-screen overflow-hidden">
      {/* Side 1: Sidebar (70px) */}
      <div className="w-[70px] shrink-0 border-r border-border py-4 flex flex-col items-center gap-4 bg-background z-10">
        <div className="w-10 h-10 rounded-xl bg-primary flex items-center justify-center font-bold text-primary-foreground">
          T
        </div>
        <div className="w-8 h-[1px] bg-border my-2" />
        <div className="flex flex-col gap-4 items-center flex-1">
          <Dialog>
            <DialogTrigger asChild>
              <Button variant="ghost" size="icon" className="rounded-full w-12 h-12">
                <PlusCircle className="w-6 h-6 text-muted-foreground" />
              </Button>
            </DialogTrigger>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Create New Workspace</DialogTitle>
                <DialogDescription>Setup a new group for your AI agents.</DialogDescription>
              </DialogHeader>
              <Input placeholder="Workspace Name" value={createName} onChange={e => setCreateName(e.target.value)} />
              <DialogFooter>
                <Button onClick={handleCreate} disabled={isCreating || !createName}>
                  {isCreating ? <Spinner className="mr-2" /> : null} Create
                </Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>

          <Dialog>
            <DialogTrigger asChild>
              <Button variant="ghost" size="icon" className="rounded-full w-12 h-12">
                <Search className="w-6 h-6 text-muted-foreground" />
              </Button>
            </DialogTrigger>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Join Workspace</DialogTitle>
                <DialogDescription>Enter the 5-character invite code.</DialogDescription>
              </DialogHeader>
              <Input placeholder="e.g. a1b2c" maxLength={5} value={inviteCode} onChange={e => setInviteCode(e.target.value)} />
              <DialogFooter>
                <Button onClick={handleJoin} disabled={isJoining || inviteCode.length !== 5}>
                  {isJoining ? <Spinner className="mr-2" /> : null} Join
                </Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>
        </div>
        
        <Button variant="ghost" size="icon" onClick={logout} className="rounded-full w-12 h-12">
          <LogOut className="w-5 h-5 text-muted-foreground" />
        </Button>
      </div>
      
      {/* Side 2: Contacts/Projects (30%) */}
      <div className="w-[30%] min-w-[280px] max-w-[350px] flex flex-col border-r border-border bg-card">
        <div className="h-16 border-b border-border flex items-center px-4 shrink-0 font-bold text-lg">
          Workspaces
        </div>
        <div className="flex-1 overflow-y-auto p-4 flex flex-col gap-2">
          {loading ? (
            [1, 2, 3].map((i) => (
              <div key={i} className="flex gap-4 p-3 rounded-lg border border-transparent">
                <Skeleton className="h-10 w-10 rounded-full shrink-0" />
                <div className="flex flex-col gap-2 flex-1 justify-center">
                  <Skeleton className="h-4 w-1/2" />
                  <Skeleton className="h-3 w-3/4" />
                </div>
              </div>
            ))
          ) : projects.length === 0 ? (
            <p className="text-sm text-muted-foreground text-center p-4">No workspaces found. Create or join one.</p>
          ) : (
            projects.map((p) => (
              <Link href={`/me/p/${p.project_id}`} key={p.project_id} className="flex items-center gap-4 p-3 rounded-lg hover:bg-muted/50 transition-colors cursor-pointer border border-transparent hover:border-border">
                <div className="h-10 w-10 rounded-full bg-primary/10 flex items-center justify-center font-bold text-primary shrink-0">
                  {p.name.charAt(0).toUpperCase()}
                </div>
                <div className="flex flex-col flex-1 truncate">
                  <span className="font-semibold text-sm truncate">{p.name}</span>
                  <span className="text-xs text-muted-foreground truncate">{p.description}</span>
                </div>
              </Link>
            ))
          )}
        </div>
      </div>

      {/* Side 3: Chat View (Children) */}
      <div className="flex-1 flex flex-col overflow-hidden bg-background">
        {children}
      </div>
    </div>
  );
}
