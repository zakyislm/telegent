import Link from "next/link";

export function LogoMark({ className = "size-5" }: { className?: string }) {
  return (
    <svg viewBox="0 0 20 20" fill="none" aria-hidden className={className}>
      <rect width="20" height="20" rx="5" fill="currentColor" />
      <circle cx="7" cy="10" r="2" fill="var(--background)" />
      <circle cx="13" cy="10" r="2" fill="var(--background)" />
      <path d="M9 10h2" stroke="var(--background)" strokeWidth="1.5" />
    </svg>
  );
}

export function Logo({ href = "/" }: { href?: string }) {
  return (
    <Link href={href} className="inline-flex items-center gap-2 text-sm font-semibold tracking-tight">
      <LogoMark />
      Telegent
    </Link>
  );
}
