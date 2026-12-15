// The search's filter sidebar: transcript, the four list filters, date range,
// sort and bookmarks, each reading and writing the calls slice.
import { useState } from "react";
import { RotateCcw } from "lucide-react";
import { useAppDispatch, useAppSelector } from "@/app/store";
import { selectToken } from "@/features/auth";
import type { SystemConfig } from "@/types";
import {
  resetFilters,
  setBookmarkedOnly,
  setDateFrom,
  setDateTo,
  setGroupFilters,
  setSort,
  setSystemFilters,
  setTagFilters,
  setTalkgroupFilters,
  setTranscript,
  toggleGroupFilter,
  toggleSystemFilter,
  toggleTagFilter,
  toggleTalkgroupFilter,
  type CallSearchFilters,
} from "../callsSlice";
import { useSearchFilterOptions } from "../hooks/useSearchFilterOptions";
import { BoxSection, ChecklistFilter } from "./SearchFilterParts";
import { formatTalkgroupLabelName, type SearchTalkgroup } from "./searchFilters";

/** Which list filter is open; one at a time. */
interface Section {
  isOpen: boolean;
  onToggleOpen: () => void;
}

interface ListFilterProps<T, K> {
  items: T[];
  picked: K[];
  section: Section;
}

const sameText = (label: string) => label;
const talkgroupText = (tg: SearchTalkgroup) =>
  formatTalkgroupLabelName(tg.label, tg.name, tg.talkgroupId);

function SystemFilter({ items, picked, section }: ListFilterProps<SystemConfig, number>) {
  const dispatch = useAppDispatch();
  return (
    <ChecklistFilter
      {...section}
      label="System"
      noun="systems"
      items={items}
      picked={picked}
      keyOf={(sys) => sys.id}
      textOf={(sys) => sys.label}
      onToggle={(id) => dispatch(toggleSystemFilter(id))}
      onClear={() => dispatch(setSystemFilters([]))}
    />
  );
}

function TalkgroupFilter({ items, picked, section }: ListFilterProps<SearchTalkgroup, number>) {
  const dispatch = useAppDispatch();
  return (
    <ChecklistFilter
      {...section}
      label="Talkgroup"
      noun="talkgroups"
      items={items}
      picked={picked}
      keyOf={(tg) => tg.id}
      textOf={talkgroupText}
      onToggle={(id) => dispatch(toggleTalkgroupFilter(id))}
      onClear={() => dispatch(setTalkgroupFilters([]))}
      tall
    />
  );
}

function GroupFilter({ items, picked, section }: ListFilterProps<string, string>) {
  const dispatch = useAppDispatch();
  return (
    <ChecklistFilter
      {...section}
      label="Group"
      noun="groups"
      items={items}
      picked={picked}
      keyOf={sameText}
      textOf={sameText}
      onToggle={(g) => dispatch(toggleGroupFilter(g))}
      onClear={() => dispatch(setGroupFilters([]))}
    />
  );
}

function TagFilter({ items, picked, section }: ListFilterProps<string, string>) {
  const dispatch = useAppDispatch();
  return (
    <ChecklistFilter
      {...section}
      label="Tag"
      noun="tags"
      items={items}
      picked={picked}
      keyOf={sameText}
      textOf={sameText}
      onToggle={(t) => dispatch(toggleTagFilter(t))}
      onClear={() => dispatch(setTagFilters([]))}
    />
  );
}

/** The four list filters, each offering only what the others leave. */
function ListFilters({ filters }: { filters: CallSearchFilters }) {
  const options = useSearchFilterOptions(filters);
  const [open, setOpen] = useState("");
  const section = (id: string): Section => ({
    isOpen: open === id,
    onToggleOpen: () => setOpen((prev) => (prev === id ? "" : id)),
  });
  return (
    <>
      <SystemFilter
        items={options.systems}
        picked={filters.systemIds}
        section={section("system")}
      />
      <TalkgroupFilter
        items={options.talkgroups}
        picked={filters.talkgroupIds}
        section={section("talkgroup")}
      />
      <GroupFilter
        items={options.groups}
        picked={filters.groupFilters}
        section={section("group")}
      />
      <TagFilter items={options.tags} picked={filters.tagFilters} section={section("tag")} />
    </>
  );
}

function TranscriptFilter({ value }: { value?: string }) {
  const dispatch = useAppDispatch();
  return (
    <BoxSection
      label="Transcript"
      active={!!value}
      onClear={() => dispatch(setTranscript(undefined))}
    >
      <input
        type="text"
        className="input input-sm w-full"
        placeholder="Search transcripts..."
        value={value ?? ""}
        onChange={(e) => dispatch(setTranscript(e.target.value || undefined))}
      />
    </BoxSection>
  );
}

function DateRangeFilter({ from, to }: { from?: string; to?: string }) {
  const dispatch = useAppDispatch();
  const clear = () => {
    dispatch(setDateFrom(undefined));
    dispatch(setDateTo(undefined));
  };
  const input = (value: string | undefined, set: typeof setDateFrom | typeof setDateTo) => (
    <input
      type="date"
      className="input input-sm w-full"
      value={value ?? ""}
      onChange={(e) => dispatch(set(e.target.value || undefined))}
    />
  );
  return (
    <BoxSection label="Date range" active={!!(from || to)} onClear={clear}>
      <div className="flex flex-col gap-2">
        {input(from, setDateFrom)}
        {input(to, setDateTo)}
      </div>
    </BoxSection>
  );
}

function SortFilter({ sort }: { sort: "asc" | "desc" }) {
  const dispatch = useAppDispatch();
  return (
    <BoxSection label="Sort" active={sort !== "desc"} onClear={() => dispatch(setSort("desc"))}>
      <select
        className="select select-sm w-full"
        value={sort}
        onChange={(e) => dispatch(setSort(e.target.value as "asc" | "desc"))}
      >
        <option value="desc">Newest first</option>
        <option value="asc">Oldest first</option>
      </select>
    </BoxSection>
  );
}

function BookmarkFilter({ on }: { on: boolean }) {
  const dispatch = useAppDispatch();
  return (
    <BoxSection label="Bookmarks" active={on} onClear={() => dispatch(setBookmarkedOnly(false))}>
      <label className="flex items-center gap-3 cursor-pointer">
        <input
          type="checkbox"
          className="toggle toggle-sm toggle-primary"
          checked={on}
          onChange={(e) => dispatch(setBookmarkedOnly(e.target.checked))}
        />
        <span className="text-sm">Bookmarked only</span>
      </label>
    </BoxSection>
  );
}

/** Reset, and on a phone the way back to the results. */
function FilterActions({ onShowResults }: { onShowResults: () => void }) {
  const dispatch = useAppDispatch();
  return (
    <>
      <button
        className="btn btn-ghost btn-sm w-full justify-start gap-2"
        onClick={() => dispatch(resetFilters())}
      >
        <RotateCcw size={14} />
        Reset filters
      </button>
      <button className="btn btn-primary btn-sm w-full md:hidden" onClick={onShowResults}>
        Show results
      </button>
    </>
  );
}

interface SearchFiltersProps {
  /** On a phone the sidebar and the results take turns; on a desktop both show. */
  visible: boolean;
  onShowResults: () => void;
}

export default function SearchFilters({ visible, onShowResults }: SearchFiltersProps) {
  const filters = useAppSelector((s) => s.calls);
  const signedIn = !!useAppSelector(selectToken);
  return (
    <div
      className={`${visible ? "flex" : "hidden"} md:flex flex-col w-full md:w-80 xl:w-136 2xl:w-xl shrink-0 border-b md:border-b-0 md:border-r border-base-300 overflow-y-auto`}
    >
      <div className="p-4 space-y-5">
        <TranscriptFilter value={filters.transcript} />
        <ListFilters filters={filters} />
        <DateRangeFilter from={filters.dateFrom} to={filters.dateTo} />
        <SortFilter sort={filters.sort} />
        {signedIn && <BookmarkFilter on={filters.bookmarkedOnly} />}
        <FilterActions onShowResults={onShowResults} />
      </div>
    </div>
  );
}
