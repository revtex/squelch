import { useEffect, useMemo } from "react";
import { useAppDispatch, useAppSelector } from "@/app/store";
import {
  setGroupFilters,
  setSystemFilters,
  setTagFilters,
  setTalkgroupFilters,
  type CallSearchFilters,
} from "../callsSlice";
import {
  availableChoices,
  droppedChoices,
  filterRowsOf,
  selectionOf,
  talkgroupsOf,
  type AvailableChoices,
  type FilterSelection,
  type SearchTalkgroup,
} from "../components/searchFilters";
import type { SystemConfig } from "@/types";

/** The choices the search's System, Talkgroup, group and tag filters offer now. */
export interface SearchFilterOptions {
  systems: SystemConfig[];
  talkgroups: SearchTalkgroup[];
  groups: string[];
  tags: string[];
}

/**
 * Works out each list filter's choices from the config and the other picks,
 * and drops picks that are no longer offered.
 */
export function useSearchFilterOptions(filters: CallSearchFilters): SearchFilterOptions {
  const config = useAppSelector((s) => s.scanner.config);
  const systems = useMemo(() => config?.systems ?? [], [config]);
  const talkgroups = useMemo(() => talkgroupsOf(systems), [systems]);
  const rows = useMemo(() => filterRowsOf(talkgroups), [talkgroups]);
  const selection = useMemo(() => selectionOf(filters), [filters]);
  const available = useMemo(() => availableChoices(rows, selection), [rows, selection]);
  // Until the config arrives there are no choices at all, and picks made
  // before it (a deep link from the admin) must survive that first render.
  useDropUnavailable(rows.length > 0, selection, available);
  return useMemo(
    () => ({
      systems: systems.filter((sys) => available.systemIds.has(sys.id)),
      talkgroups: talkgroups.filter((tg) => available.talkgroupIds.has(tg.id)),
      groups: available.groups,
      tags: available.tags,
    }),
    [systems, talkgroups, available],
  );
}

function useDropUnavailable(ready: boolean, sel: FilterSelection, avail: AvailableChoices) {
  const dispatch = useAppDispatch();
  useEffect(() => {
    if (!ready) return;
    const kept = droppedChoices(sel, avail);
    if (kept.systemIds) dispatch(setSystemFilters(kept.systemIds));
    if (kept.talkgroupIds) dispatch(setTalkgroupFilters(kept.talkgroupIds));
    if (kept.groups) dispatch(setGroupFilters(kept.groups));
    if (kept.tags) dispatch(setTagFilters(kept.tags));
  }, [dispatch, ready, sel, avail]);
}
