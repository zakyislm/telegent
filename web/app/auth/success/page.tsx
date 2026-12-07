"use client";

import { useEffect, Suspense } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Spinner } from "@/components/ui/spinner";
import { setSessionToken } from "@/lib/api";

function Signing() {
  return (
    <div className="flex h-dvh items-center justify-center gap-2 text-sm text-muted-foreground" role="status">
      <Spinner className="size-4" /> Signing you in…
    </div>
  );
}

function SuccessHandler() {
  const router = useRouter();
  const searchParams = useSearchParams();

  useEffect(() => {
    const token = searchParams.get("token");
    if (token) {
      setSessionToken(token);
      router.replace("/me");
    } else {
      router.replace("/");
    }
  }, [router, searchParams]);

  return <Signing />;
}

export default function AuthSuccessPage() {
  return (
    <Suspense fallback={<Signing />}>
      <SuccessHandler />
    </Suspense>
  );
}
