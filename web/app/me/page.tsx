export default function MeEmptyPage() {
  return (
    <div className="flex-1 flex items-center justify-center bg-muted/10 h-full">
      <div className="text-center space-y-4">
        <div className="w-24 h-24 bg-muted rounded-full flex items-center justify-center mx-auto mb-6 text-muted-foreground">
          <svg className="w-10 h-10" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M17 8h2a2 2 0 012 2v6a2 2 0 01-2 2h-2v4l-4-4H9a1.994 1.994 0 01-1.414-.586m0 0L11 14h4a2 2 0 002-2V6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2v4l.586-.586z" /></svg>
        </div>
        <h2 className="text-2xl font-semibold">Telegent Workspace</h2>
        <p className="text-muted-foreground">Select a workspace on the left to start chatting with your agents.</p>
      </div>
    </div>
  );
}
