import { Skeleton } from "@/components/ui/skeleton";
import Link from "next/link";

export default function MeLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex h-screen overflow-hidden">
      {/* Side 1: Sidebar (70px) */}
      <div className="w-[70px] shrink-0 bg-muted/20 py-4 flex flex-col items-center gap-4">
        <Skeleton className="h-12 w-12 rounded-xl" />
        <div className="w-8 h-[2px] bg-muted rounded-full my-2" />
        <div className="flex flex-col gap-4 items-center">
          {[1, 2, 3, 4, 5].map((i) => (
            <Skeleton key={i} className="h-12 w-12 rounded-full" />
          ))}
        </div>
      </div>
      
      {/* Side 2: Contacts (30%) */}
      <div className="w-[30%] min-w-[280px] max-w-[350px] p-6 flex flex-col">
        <Skeleton className="h-8 w-48 mb-6" />
        <div className="flex-1 flex flex-col gap-4">
          {[1, 2, 3, 4].map((i) => (
            <Link href={`/me/discussions/grup-rahasia-${i}`} key={i} className="flex gap-4 p-4 rounded-lg hover:bg-muted/50 transition-colors cursor-pointer">
              <Skeleton className="h-12 w-12 rounded-full shrink-0" />
              <div className="flex flex-col gap-2 flex-1">
                <Skeleton className="h-4 w-1/3" />
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-2/3" />
              </div>
            </Link>
          ))}
        </div>
      </div>

      {/* Side 3: Chat View (45%) */}
      <div className="w-[45%] flex-1 overflow-hidden bg-muted/5">
        {children}
      </div>
    </div>
  );
}
