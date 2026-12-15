// Full-screen call search: the filter sidebar beside the paged results.
import { useMemo, useState, type ReactNode } from "react";
import { RefreshCw, SlidersHorizontal, X } from "lucide-react";
import { useAppSelector } from "@/app/store";
import { useSearchCallsQuery } from "../callsSlice";
import SearchFilters from "./SearchFilters";
import SearchResults from "./SearchResults";
import { activeFilterCount, searchQueryParams } from "./searchFilters";

interface SearchPanelProps {
  isOpen: boolean;
  onClose: () => void;
}

interface SearchHeaderProps {
  filterCount: number;
  isFetching: boolean;
  showFilters: boolean;
  onToggleFilters: () => void;
  onRefresh: () => void;
  onClose: () => void;
}

function HeaderButton(props: {
  label: string;
  onClick: () => void;
  extra?: string;
  disabled?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      className={`btn btn-ghost btn-sm btn-circle ${props.extra ?? ""}`}
      onClick={props.onClick}
      aria-label={props.label}
      disabled={props.disabled}
    >
      {props.children}
    </button>
  );
}

function SearchHeader(props: SearchHeaderProps) {
  const { filterCount, isFetching, showFilters } = props;
  return (
    <div className="flex items-center gap-2 border-b border-base-300 px-4 py-3 shrink-0">
      <h2 className="text-lg font-semibold">Search Calls</h2>
      {filterCount > 0 && <span className="badge badge-primary badge-sm">{filterCount}</span>}
      <div className="ml-auto flex items-center gap-1">
        <HeaderButton label="Toggle filters" extra="md:hidden" onClick={props.onToggleFilters}>
          <SlidersHorizontal size={16} className={showFilters ? "text-primary" : ""} />
        </HeaderButton>
        <HeaderButton label="Refresh" onClick={props.onRefresh} disabled={isFetching}>
          <RefreshCw size={16} className={isFetching ? "animate-spin" : ""} />
        </HeaderButton>
        <HeaderButton label="Close" onClick={props.onClose}>
          <X size={18} />
        </HeaderButton>
      </div>
    </div>
  );
}

export default function SearchPanel({ isOpen, onClose }: SearchPanelProps) {
  const filters = useAppSelector((s) => s.calls);
  const params = useMemo(() => searchQueryParams(filters), [filters]);
  const { data, isFetching, refetch } = useSearchCallsQuery(params, { skip: !isOpen });
  // On a phone the filters and the results take turns.
  const [showFilters, setShowFilters] = useState(false);
  if (!isOpen) return null;
  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-base-100">
      <SearchHeader
        filterCount={activeFilterCount(filters)}
        isFetching={isFetching}
        showFilters={showFilters}
        onToggleFilters={() => setShowFilters((v) => !v)}
        onRefresh={() => void refetch()}
        onClose={onClose}
      />
      <div className="flex flex-1 min-h-0 flex-col md:flex-row">
        <SearchFilters visible={showFilters} onShowResults={() => setShowFilters(false)} />
        <SearchResults visible={!showFilters} data={data} isFetching={isFetching} />
      </div>
    </div>
  );
}
