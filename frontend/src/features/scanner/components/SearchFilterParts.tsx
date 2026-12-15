// The search sidebar's building blocks, with no store access: sections, rows
// and a searchable checklist.
import { useState, type ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { matchingQuery } from "./searchFilters";

const TITLE = "text-xs font-semibold uppercase tracking-wide text-base-content/60";

function ClearButton({ onClear }: { onClear: () => void }) {
  return (
    <button
      type="button"
      onClick={onClear}
      className="text-xs text-base-content/40 hover:text-error transition-colors"
    >
      Clear
    </button>
  );
}

interface BoxSectionProps {
  label: string;
  /** Whether the filter is set, which offers Clear. */
  active: boolean;
  onClear: () => void;
  children: ReactNode;
}

/** An always-open filter box: transcript, date range, sort, bookmarks. */
export function BoxSection({ label, active, onClear, children }: BoxSectionProps) {
  return (
    <div className="rounded border border-base-300 bg-base-100 p-3">
      <div className="mb-2 flex items-center justify-between">
        <span className={TITLE}>{label}</span>
        {active && <ClearButton onClear={onClear} />}
      </div>
      {children}
    </div>
  );
}

interface FilterSectionProps {
  label: string;
  count: number;
  isOpen: boolean;
  onToggle: () => void;
  onClear: () => void;
  children: ReactNode;
}

/** A collapsible list filter, with how many choices are picked. */
function FilterSection({ label, count, isOpen, onToggle, onClear, children }: FilterSectionProps) {
  const turn = isOpen ? "rotate-0" : "-rotate-90";
  return (
    <div className="rounded border border-base-300 bg-base-100">
      <div className="flex items-center gap-2 px-3 py-2">
        <button
          type="button"
          onClick={onToggle}
          className="flex flex-1 items-center gap-2 text-left"
          aria-expanded={isOpen}
        >
          <ChevronDown
            size={14}
            className={`shrink-0 text-base-content/60 transition-transform ${turn}`}
          />
          <span className={TITLE}>{label}</span>
          {count > 0 && <span className="badge badge-xs badge-primary">{count}</span>}
        </button>
        {count > 0 && <ClearButton onClear={onClear} />}
      </div>
      {isOpen && <div className="space-y-0.5 px-3 pb-3">{children}</div>}
    </div>
  );
}

interface CheckItemProps {
  checked: boolean;
  onChange: () => void;
  label: string;
  title?: string;
}

function CheckItem({ checked, onChange, label, title }: CheckItemProps) {
  return (
    <label className="flex items-center gap-2 py-1 px-1 -mx-1 cursor-pointer rounded hover:bg-base-200 group">
      <input
        type="checkbox"
        className="checkbox checkbox-sm checkbox-primary shrink-0"
        checked={checked}
        onChange={onChange}
      />
      <span
        className="text-sm truncate text-base-content/80 group-hover:text-base-content"
        title={title}
      >
        {label}
      </span>
    </label>
  );
}

export interface ChecklistFilterProps<T, K> {
  label: string;
  /** "systems", "talkgroups", …: the search box's placeholder. */
  noun: string;
  items: T[];
  picked: K[];
  keyOf: (item: T) => K;
  textOf: (item: T) => string;
  isOpen: boolean;
  onToggleOpen: () => void;
  onToggle: (key: K) => void;
  onClear: () => void;
  /** Taller for the long Talkgroup list. */
  tall?: boolean;
}

/** The checkboxes, the picked ones ticked. The long Talkgroup names get a tooltip. */
function CheckList<T, K extends string | number>(props: ChecklistFilterProps<T, K>) {
  const { items, picked, keyOf, textOf, onToggle, tall } = props;
  return (
    <div className={`${tall ? "max-h-56" : "max-h-44"} overflow-y-auto pr-1 space-y-0.5`}>
      {items.map((item) => (
        <CheckItem
          key={keyOf(item)}
          checked={picked.includes(keyOf(item))}
          onChange={() => onToggle(keyOf(item))}
          label={textOf(item)}
          title={tall ? textOf(item) : undefined}
        />
      ))}
    </div>
  );
}

/** A collapsible list of checkboxes with a box to search it. */
export function ChecklistFilter<T, K extends string | number>(props: ChecklistFilterProps<T, K>) {
  const [query, setQuery] = useState("");
  return (
    <FilterSection
      label={props.label}
      count={props.picked.length}
      isOpen={props.isOpen}
      onToggle={props.onToggleOpen}
      onClear={props.onClear}
    >
      <input
        type="text"
        className="input input-xs w-full mb-2"
        placeholder={`Search ${props.noun}...`}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />
      <CheckList {...props} items={matchingQuery(props.items, query, props.textOf)} />
    </FilterSection>
  );
}
