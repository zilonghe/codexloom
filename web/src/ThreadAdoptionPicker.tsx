import type { AdoptableThread } from "./types";
import { Input } from "./components/ui/input";

export function ThreadAdoptionPicker({
  search,
  onSearchChange,
  threads,
  selectedThreadId,
  loading,
  error,
  onSelect,
}: {
  search: string;
  onSearchChange: (value: string) => void;
  threads: AdoptableThread[];
  selectedThreadId: string;
  loading: boolean;
  error: string;
  onSelect: (thread: AdoptableThread) => void;
}) {
  return (
    <div className="min-w-0 space-y-2 rounded-sm border border-border bg-muted/15 p-3">
      <label className="block min-w-0 space-y-1.5 text-[11px] font-medium text-muted-foreground">
        Search local Threads
        <Input value={search} onChange={(event) => onSearchChange(event.target.value)} placeholder="Thread title" spellCheck={false} />
      </label>
      <div className="max-h-48 min-w-0 space-y-1 overflow-x-hidden overflow-y-auto" aria-label="Local Codex Threads">
        {loading ? <div className="flex items-center justify-center gap-2 py-6 text-[11px] text-muted-foreground"><span className="spinner size-3" />Loading Threads</div> : null}
        {!loading && error ? <div className="rounded-sm border border-destructive/30 bg-destructive/5 px-3 py-2 text-[11px] text-destructive">{error}</div> : null}
        {!loading && !error && threads.length === 0 ? <div className="py-6 text-center text-[11px] text-muted-foreground">No local Threads found.</div> : null}
        {!loading ? threads.map((thread) => {
          const selected = thread.id === selectedThreadId;
          return <button
            type="button"
            key={thread.id}
            disabled={!thread.adoptable}
            onClick={() => onSelect(thread)}
            className={`w-full min-w-0 overflow-hidden rounded-sm border px-2.5 py-2 text-left outline-none transition focus-visible:ring-2 focus-visible:ring-ring/30 ${selected ? "border-ring bg-selection" : "border-border bg-background hover:bg-muted/55"} disabled:cursor-not-allowed disabled:opacity-55`}
          >
            <span className="flex min-w-0 items-center gap-2">
              <span className="min-w-0 flex-1 truncate text-[11.5px] font-semibold">{thread.name || thread.preview || thread.id}</span>
              <span className={`shrink-0 font-mono text-[8.5px] uppercase ${thread.adoptable ? "text-success" : "text-muted-foreground"}`}>{thread.status}</span>
            </span>
            <span className="mt-1 block truncate font-mono text-[9.5px] text-muted-foreground" title={thread.cwd}>{thread.cwd}</span>
            <span className="mt-1 block truncate text-[9.5px] text-muted-foreground">{thread.unavailableWhy || `Updated ${new Date(thread.updatedAt * 1000).toLocaleString()}`}</span>
          </button>;
        }) : null}
      </div>
      {selectedThreadId ? <div className="max-w-full truncate font-mono text-[9px] text-muted-foreground" title={selectedThreadId}>Thread {selectedThreadId}</div> : null}
    </div>
  );
}
