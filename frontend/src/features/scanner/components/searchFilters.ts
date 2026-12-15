// The call search's rules, with no React: which filter choices are left,
// which picked ones to drop, the query, and a result as a playable Call.
import type { SystemConfig, TalkgroupConfig } from "@/types";
import type { CallSearchFilters, CallSearchParams, CallSearchResult } from "../callsSlice";
import type { Call } from "../types";

/** A Talkgroup with the System it belongs to. */
export interface SearchTalkgroup extends TalkgroupConfig {
  systemId: number;
  systemLabel: string;
}

/** What one Talkgroup offers each filter. talkgroupId is its row id. */
export interface FilterRow {
  systemId: number;
  talkgroupId: number;
  group: string;
  tag: string;
}

/** The picked choices of the four list filters. */
export interface FilterSelection {
  systemIds: number[];
  talkgroupIds: number[];
  groups: string[];
  tags: string[];
}

/** The choices each list filter still offers, given what the others picked. */
export interface AvailableChoices {
  systemIds: Set<number>;
  talkgroupIds: Set<number>;
  groups: string[];
  tags: string[];
}

/** "TG-A1 - Alpha One", or whichever of the two is set, or the TGID. */
export function formatTalkgroupLabelName(
  label?: string,
  name?: string,
  talkgroupId?: number,
): string {
  const cleanLabel = (label ?? "").trim();
  const cleanName = (name ?? "").trim();
  if (cleanLabel && cleanName && cleanLabel !== cleanName) return `${cleanLabel} - ${cleanName}`;
  if (cleanLabel || cleanName) return cleanLabel || cleanName;
  return talkgroupId != null ? `TGID: ${talkgroupId}` : "(Unnamed Talkgroup)";
}

export function talkgroupsOf(systems: SystemConfig[]): SearchTalkgroup[] {
  return systems.flatMap((sys) =>
    (sys.talkgroups ?? []).map((tg) => ({ ...tg, systemId: sys.id, systemLabel: sys.label })),
  );
}

export function filterRowsOf(talkgroups: SearchTalkgroup[]): FilterRow[] {
  return talkgroups.map((tg) => ({
    systemId: tg.systemId,
    talkgroupId: tg.id,
    group: tg.group ?? "",
    tag: tg.tag ?? "",
  }));
}

export function selectionOf(filters: CallSearchFilters): FilterSelection {
  return {
    systemIds: filters.systemIds,
    talkgroupIds: filters.talkgroupIds,
    groups: filters.groupFilters,
    tags: filters.tagFilters,
  };
}

/** Nothing picked lets every value through. */
function allows<T>(picked: readonly T[], value: T): boolean {
  return picked.length === 0 || picked.includes(value);
}

export function matchesSelection(row: FilterRow, sel: FilterSelection): boolean {
  return (
    allows(sel.systemIds, row.systemId) &&
    allows(sel.talkgroupIds, row.talkgroupId) &&
    allows(sel.groups, row.group) &&
    allows(sel.tags, row.tag)
  );
}

function sortedLabels(labels: Set<string>): string[] {
  return [...labels].filter(Boolean).sort((a, b) => a.localeCompare(b));
}

/**
 * Each filter's choices are the values of the rows the other three filters
 * let through, so picking a System narrows the Talkgroups, groups and tags
 * but never the Systems themselves.
 */
export function availableChoices(rows: FilterRow[], sel: FilterSelection): AvailableChoices {
  const valuesWithout = <T>(own: keyof FilterSelection, value: (row: FilterRow) => T): Set<T> =>
    new Set(rows.filter((r) => matchesSelection(r, { ...sel, [own]: [] })).map(value));
  return {
    systemIds: valuesWithout("systemIds", (r) => r.systemId),
    talkgroupIds: valuesWithout("talkgroupIds", (r) => r.talkgroupId),
    groups: sortedLabels(valuesWithout("groups", (r) => r.group)),
    tags: sortedLabels(valuesWithout("tags", (r) => r.tag)),
  };
}

/** The picked choices no longer offered dropped, for each filter where any were. */
export function droppedChoices(
  sel: FilterSelection,
  avail: AvailableChoices,
): Partial<FilterSelection> {
  const kept: FilterSelection = {
    systemIds: sel.systemIds.filter((id) => avail.systemIds.has(id)),
    talkgroupIds: sel.talkgroupIds.filter((id) => avail.talkgroupIds.has(id)),
    groups: sel.groups.filter((g) => avail.groups.includes(g)),
    tags: sel.tags.filter((t) => avail.tags.includes(t)),
  };
  const keys = Object.keys(kept) as (keyof FilterSelection)[];
  const changed = keys.filter((k) => kept[k].length !== sel[k].length);
  return Object.fromEntries(changed.map((k) => [k, kept[k]]));
}

/** The items whose text contains the query, ignoring case; all of them for a blank query. */
export function matchingQuery<T>(items: T[], query: string, text: (item: T) => string): T[] {
  const q = query.trim().toLowerCase();
  return q ? items.filter((item) => text(item).toLowerCase().includes(q)) : items;
}

/** The search request for the filters. A date range covers the whole of its last day. */
export function searchQueryParams(filters: CallSearchFilters): CallSearchParams {
  const params: CallSearchParams = {
    systemIds: filters.systemIds,
    talkgroupIds: filters.talkgroupIds,
    groupFilters: filters.groupFilters,
    tagFilters: filters.tagFilters,
    transcript: filters.transcript,
    page: filters.page,
    limit: filters.limit,
    sort: filters.sort,
  };
  if (filters.dateFrom) params.dateFrom = unixSeconds(filters.dateFrom);
  if (filters.dateTo) params.dateTo = unixSeconds(filters.dateTo + "T23:59:59");
  if (filters.bookmarkedOnly) params.bookmarkedOnly = true;
  return params;
}

function unixSeconds(date: string): number {
  return Math.floor(new Date(date).getTime() / 1000);
}

/** How many filters differ from a fresh search; the header badge shows it. */
export function activeFilterCount(filters: CallSearchFilters): number {
  return [
    filters.systemIds.length > 0,
    filters.talkgroupIds.length > 0,
    filters.groupFilters.length > 0,
    filters.tagFilters.length > 0,
    !!filters.dateFrom,
    !!filters.dateTo,
    filters.bookmarkedOnly,
    !!filters.transcript,
    filters.sort !== "desc",
  ].filter(Boolean).length;
}

/** A search result as the Call audioPlayer plays. */
export function searchResultToCall(call: CallSearchResult): Call {
  const { id, systemId, talkgroupId } = call;
  return {
    ...pickCallFields(call),
    id,
    audioName: call.audioName || `call-${id}`,
    audioType: call.audioType || "audio/mpeg",
    systemId,
    system: systemId,
    talkgroupId,
    talkgroup: talkgroupId,
  };
}

function pickCallFields(call: CallSearchResult) {
  const { dateTime, frequency, duration, source, site, channel, decoder } = call;
  const { errorCount, spikeCount, talkerAlias, systemLabel, transcript } = call;
  const { talkgroupLabel, talkgroupName, talkgroupTag, talkgroupGroup } = call;
  return {
    ...{ dateTime, frequency, duration, source, site, channel, decoder },
    ...{ errorCount, spikeCount, talkerAlias, systemLabel, transcript },
    ...{ talkgroupLabel, talkgroupName, talkgroupTag, talkgroupGroup },
  };
}
