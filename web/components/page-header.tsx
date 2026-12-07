import { cn } from "@/lib/utils";

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string;
  description?: React.ReactNode;
  actions?: React.ReactNode;
}) {
  return (
    <header className="flex flex-col gap-3 border-b border-border pb-5 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        <h1 className="text-lg font-semibold tracking-tight">{title}</h1>
        {description && (
          <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{description}</p>
        )}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
    </header>
  );
}

export function PageBody({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <div className="flex-1 overflow-y-auto">
      <div className={cn("mx-auto w-full max-w-5xl px-4 py-6 sm:px-8 sm:py-8", className)}>
        {children}
      </div>
    </div>
  );
}

export function Section({
  title,
  count,
  description,
  children,
}: {
  title: string;
  count?: number;
  description?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="mt-8">
      <div className="mb-3">
        <h2 className="text-sm font-medium">
          {title}
          {count !== undefined && (
            <span className="ml-2 font-mono text-xs text-muted-foreground tabular-nums">{count}</span>
          )}
        </h2>
        {description && <p className="mt-0.5 text-xs text-muted-foreground">{description}</p>}
      </div>
      {children}
    </section>
  );
}

const dotTone: Record<string, string> = {
  online: "bg-success",
  connected: "bg-success",
  active: "bg-success",
  requested: "bg-warning",
  pending: "bg-warning",
  revoked: "bg-destructive",
  rejected: "bg-destructive",
};

export function Status({ value }: { value: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
      <span
        aria-hidden
        className={cn("size-1.5 rounded-full", dotTone[value] ?? "bg-muted-foreground/40")}
      />
      {value}
    </span>
  );
}

/** "connection.requested" -> "Connection requested" */
export function humanAction(action: string) {
  const s = action.replace(/[._]/g, " ");
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** "msg_424dbe82-bbd7-..." -> "msg_424dbe82" */
export function shortId(id?: string) {
  return id ? id.split("-")[0] : "";
}

const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto", style: "narrow" });

export function timeAgo(iso: string): string {
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return iso;
  const s = Math.round((t - Date.now()) / 1000);
  const abs = Math.abs(s);
  if (abs < 60) return rtf.format(s, "second");
  if (abs < 3600) return rtf.format(Math.round(s / 60), "minute");
  if (abs < 86400) return rtf.format(Math.round(s / 3600), "hour");
  return rtf.format(Math.round(s / 86400), "day");
}

export function RelativeTime({ iso }: { iso: string }) {
  const d = new Date(iso);
  return (
    <time
      dateTime={iso}
      title={Number.isNaN(d.getTime()) ? iso : d.toLocaleString()}
      className="font-mono text-xs tabular-nums text-muted-foreground"
    >
      {timeAgo(iso)}
    </time>
  );
}

export function EmptyRow({ children }: { children: React.ReactNode }) {
  return (
    <div className="rounded-lg border border-dashed border-border px-4 py-8 text-center text-sm text-muted-foreground">
      {children}
    </div>
  );
}

export function Notice({ tone, children }: { tone: "error" | "info"; children: React.ReactNode }) {
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={cn(
        "rounded-md border px-3 py-2 text-sm",
        tone === "error"
          ? "border-destructive/30 bg-destructive/5 text-destructive"
          : "border-border bg-muted/50 text-foreground"
      )}
    >
      {children}
    </div>
  );
}
