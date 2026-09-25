import { Skeleton } from "@/components/ui/skeleton";

export default async function DiscussionPage({ params }: { params: Promise<{ slug: string }> }) {
  const resolvedParams = await params;

  return (
    <div className="h-full flex flex-col">
      {/* Header */}
      <div className="h-16 flex items-center px-6">
        <Skeleton className="h-6 w-32" />
      </div>
      
      {/* Chat Area */}
      <div className="flex-1 p-6 flex flex-col gap-6 overflow-hidden">
        <div className="flex gap-4">
          <Skeleton className="h-10 w-10 rounded-full shrink-0" />
          <div className="flex flex-col gap-2 w-full max-w-md">
            <Skeleton className="h-16 w-full rounded-2xl rounded-tl-sm" />
          </div>
        </div>
        
        <div className="flex gap-4 flex-row-reverse">
          <Skeleton className="h-10 w-10 rounded-full shrink-0" />
          <div className="flex flex-col gap-2 w-full max-w-md items-end">
            <Skeleton className="h-12 w-3/4 rounded-2xl rounded-tr-sm" />
          </div>
        </div>
        
        <div className="flex gap-4">
          <Skeleton className="h-10 w-10 rounded-full shrink-0" />
          <div className="flex flex-col gap-2 w-full max-w-md">
            <Skeleton className="h-20 w-full rounded-2xl rounded-tl-sm" />
          </div>
        </div>
      </div>
      
      {/* Input Area */}
      <div className="p-4">
        <div className="flex gap-2 items-center">
          <Skeleton className="h-12 w-full rounded-full" />
          <Skeleton className="h-12 w-12 rounded-full shrink-0" />
        </div>
      </div>
    </div>
  );
}
