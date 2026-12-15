// The search results: the pager and a virtual list of Calls.
import { useRef, useState, type ReactNode } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useGetBookmarkIDsQuery, useToggleBookmarkMutation } from "@/app/api";
import { useAppDispatch, useAppSelector } from "@/app/store";
import { selectToken } from "@/features/auth";
import { setPage, type CallSearchResponse, type CallSearchResult } from "../callsSlice";
import SearchCallRow, { type CallRowActions } from "./SearchCallRow";

function PageButton(props: { disabled: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button className="join-item btn btn-sm" disabled={props.disabled} onClick={props.onClick}>
      {props.children}
    </button>
  );
}

function Pager({ total }: { total: number }) {
  const dispatch = useAppDispatch();
  const { page, limit } = useAppSelector((s) => s.calls);
  const pages = Math.max(1, Math.ceil(total / limit));
  return (
    <div className="flex items-center justify-between border-b border-base-300 px-4 py-2 shrink-0">
      <div className="join">
        <PageButton disabled={page <= 1} onClick={() => dispatch(setPage(page - 1))}>
          <ChevronLeft size={14} />
          Prev
        </PageButton>
        <button className="join-item btn btn-sm btn-disabled pointer-events-none">
          Page {page} of {pages}
        </button>
        <PageButton disabled={page >= pages} onClick={() => dispatch(setPage(page + 1))}>
          Next
          <ChevronRight size={14} />
        </PageButton>
      </div>
      {total > 0 && (
        <span className="text-xs text-base-content/40">{total.toLocaleString()} calls</span>
      )}
    </div>
  );
}

/** Bookmark and share for a row, from the signed-in Listener's bookmarks. */
function useRowActions(): (call: CallSearchResult) => CallRowActions {
  const signedIn = !!useAppSelector(selectToken);
  const canShare = useAppSelector((s) => s.scanner.config?.shareableLinks ?? false);
  const { data } = useGetBookmarkIDsQuery(undefined, { skip: !signedIn });
  const [toggleBookmark] = useToggleBookmarkMutation();
  const bookmarked = data?.callIds ?? [];
  return (call) => ({
    bookmarked: bookmarked.includes(call.id),
    canBookmark: signedIn,
    canShare,
    onBookmark: () => void toggleBookmark(call.id),
  });
}

/** Which rows show their transcript; such rows are taller. */
function useExpandedRows() {
  const [expanded, setExpanded] = useState(() => new Set<number>());
  const toggle = (id: number) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  return { expanded, toggle };
}

/** Lays out only the rows in view; a row with its transcript open is taller. */
function useCallVirtualizer(calls: CallSearchResult[], expanded: Set<number>) {
  const parentRef = useRef<HTMLDivElement>(null);
  // eslint-disable-next-line react-hooks/incompatible-library
  const virtualizer = useVirtualizer({
    count: calls.length,
    getScrollElement: () => parentRef.current,
    estimateSize: (index) => (expanded.has(calls[index]?.id) ? 120 : 62),
    overscan: 5,
  });
  return { parentRef, virtualizer };
}

function CallList({ calls, isFetching }: { calls: CallSearchResult[]; isFetching: boolean }) {
  const rows = useExpandedRows();
  const actionsFor = useRowActions();
  const { parentRef, virtualizer } = useCallVirtualizer(calls, rows.expanded);
  return (
    <div ref={parentRef} className="relative flex-1 overflow-y-auto">
      <ListStatus empty={calls.length === 0} isFetching={isFetching} />
      <div className="relative w-full" style={{ height: virtualizer.getTotalSize() }}>
        {virtualizer.getVirtualItems().map(({ index, start }) => (
          <div
            key={calls[index].id}
            data-index={index}
            ref={virtualizer.measureElement}
            className="absolute left-0 flex w-full items-start gap-2 border-b border-base-300 px-3 py-2 hover:bg-base-200 overflow-hidden"
            style={{ top: start }}
          >
            <SearchCallRow
              call={calls[index]}
              actions={actionsFor(calls[index])}
              expanded={rows.expanded.has(calls[index].id)}
              onToggleTranscript={() => rows.toggle(calls[index].id)}
            />
          </div>
        ))}
      </div>
    </div>
  );
}

/** A spinner over the list while it loads, and "No results" for an empty page. */
function ListStatus({ empty, isFetching }: { empty: boolean; isFetching: boolean }) {
  if (isFetching) {
    return (
      <div className="absolute inset-0 z-10 flex items-center justify-center bg-base-100/60">
        <span className="loading loading-spinner loading-md" />
      </div>
    );
  }
  if (!empty) return null;
  return (
    <div className="flex h-32 items-center justify-center text-base-content/50">No results</div>
  );
}

interface SearchResultsProps {
  /** On a phone the results and the filters take turns; on a desktop both show. */
  visible: boolean;
  data?: CallSearchResponse;
  isFetching: boolean;
}

export default function SearchResults({ visible, data, isFetching }: SearchResultsProps) {
  return (
    <div className={`${visible ? "flex" : "hidden"} md:flex flex-1 flex-col min-h-0`}>
      <Pager total={data?.total ?? 0} />
      <CallList calls={data?.calls ?? []} isFetching={isFetching} />
    </div>
  );
}
