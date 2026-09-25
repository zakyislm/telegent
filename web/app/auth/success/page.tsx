"use client";

import { useEffect, Suspense } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Spinner } from "@/components/ui/spinner";

function SuccessHandler() {
  const router = useRouter();
  const searchParams = useSearchParams();

  useEffect(() => {
    const token = searchParams.get("token");
    if (token) {
      // Set cookie for 1 day
      document.cookie = `telegent_session=${token}; path=/; max-age=86400`;
      router.replace("/me");
    } else {
      router.replace("/");
    }
  }, [router, searchParams]);

  return (
    <div className="h-screen w-full flex flex-col items-center justify-center bg-background text-foreground">
      <Spinner size="lg" className="mb-4" />
      <p className="text-muted-foreground animate-pulse">Authenticating...</p>
    </div>
  );
}

export default function AuthSuccessPage() {
  return (
    <Suspense fallback={<div className="h-screen w-full flex items-center justify-center"><Spinner size="lg" /></div>}>
      <SuccessHandler />
    </Suspense>
  );
}
