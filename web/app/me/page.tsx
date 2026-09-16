import { Skeleton } from "@/components/ui/skeleton";

export default function MePage() {
  return (
    <div className="h-full flex items-center justify-center p-6 text-muted-foreground">
      {/* Empty chat placeholder (Side 3) */}
      <div className="flex flex-col items-center gap-4 opacity-20">
        <div className="w-24 h-24 rounded-full bg-muted"></div>
        <div className="h-4 w-48 bg-muted rounded-md"></div>
      </div>
    </div>
  );
}
