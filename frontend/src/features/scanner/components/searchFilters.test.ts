import { describe, expect, it } from "vitest";
import type { SystemConfig } from "@/types";
import type { CallSearchFilters, CallSearchResult } from "../callsSlice";
import {
  activeFilterCount,
  availableChoices,
  droppedChoices,
  filterRowsOf,
  formatTalkgroupLabelName,
  matchingQuery,
  searchQueryParams,
  searchResultToCall,
  talkgroupsOf,
  type FilterSelection,
} from "./searchFilters";

const tg = (id: number, group?: string, tag?: string) => ({
  id,
  talkgroupId: id * 10,
  label: `TG ${id}`,
  name: "",
  group,
  tag,
  ledColor: "",
});

const systems: SystemConfig[] = [
  {
    id: 1,
    systemId: 100,
    label: "Alpha",
    ledColor: "",
    talkgroups: [tg(10, "Police", "Law"), tg(11, "Fire", "Fire")],
  },
  {
    id: 2,
    systemId: 101,
    label: "Beta",
    ledColor: "",
    talkgroups: [tg(20, "Police", "EMS"), tg(21)],
  },
];
const rows = filterRowsOf(talkgroupsOf(systems));
const none: FilterSelection = { systemIds: [], talkgroupIds: [], groups: [], tags: [] };

const filters = (over: Partial<CallSearchFilters> = {}): CallSearchFilters => ({
  systemIds: [],
  talkgroupIds: [],
  groupFilters: [],
  tagFilters: [],
  sort: "desc",
  page: 1,
  limit: 25,
  bookmarkedOnly: false,
  downloadMode: false,
  ...over,
});

describe("availableChoices", () => {
  it("offers everything, without blank groups or tags, when nothing is picked", () => {
    const a = availableChoices(rows, none);
    expect([...a.systemIds]).toEqual([1, 2]);
    expect([...a.talkgroupIds]).toEqual([10, 11, 20, 21]);
    expect(a.groups).toEqual(["Fire", "Police"]);
    expect(a.tags).toEqual(["EMS", "Fire", "Law"]);
  });

  it("narrows the other filters by a pick, but never the picked filter itself", () => {
    const a = availableChoices(rows, { ...none, groups: ["Police"] });
    expect([...a.systemIds]).toEqual([1, 2]);
    expect([...a.talkgroupIds]).toEqual([10, 20]);
    expect(a.groups).toEqual(["Fire", "Police"]);
    expect(a.tags).toEqual(["EMS", "Law"]);
  });

  it("combines picks across filters", () => {
    const a = availableChoices(rows, { ...none, systemIds: [2], groups: ["Police"] });
    expect([...a.talkgroupIds]).toEqual([20]);
    expect(a.tags).toEqual(["EMS"]);
    expect(a.groups).toEqual(["Police"]);
  });
});

describe("droppedChoices", () => {
  it("returns only the filters that lost a pick, with what is left", () => {
    // System 2 offers Talkgroups 20 and 21, so 10 goes; 2 stays, as 20 is in it.
    const sel = { ...none, systemIds: [2], talkgroupIds: [10, 20] };
    expect(droppedChoices(sel, availableChoices(rows, sel))).toEqual({ talkgroupIds: [20] });
  });

  it("returns nothing when every pick is still offered", () => {
    const sel = { ...none, systemIds: [1], groups: ["Fire"] };
    expect(droppedChoices(sel, availableChoices(rows, sel))).toEqual({});
  });
});

describe("searchQueryParams", () => {
  it("sends dates as unix seconds, the last day to its end, and bookmarks only when on", () => {
    const p = searchQueryParams(filters({ dateFrom: "2026-12-01", dateTo: "2026-12-02" }));
    expect(p.dateFrom).toBe(Math.floor(new Date("2026-12-01").getTime() / 1000));
    expect(p.dateTo).toBe(Math.floor(new Date("2026-12-02T23:59:59").getTime() / 1000));
    expect(p).not.toHaveProperty("bookmarkedOnly");
    expect(searchQueryParams(filters({ bookmarkedOnly: true })).bookmarkedOnly).toBe(true);
  });
});

describe("activeFilterCount", () => {
  it("counts each filter that differs from a fresh search once", () => {
    expect(activeFilterCount(filters())).toBe(0);
    const busy = filters({
      systemIds: [1, 2],
      dateFrom: "2026-12-01",
      transcript: "fire",
      sort: "asc",
    });
    expect(activeFilterCount(busy)).toBe(4);
  });
});

describe("formatTalkgroupLabelName and matchingQuery", () => {
  it("joins a distinct label and name, and falls back to the TGID", () => {
    expect(formatTalkgroupLabelName("TG-A1", "Alpha One", 200)).toBe("TG-A1 - Alpha One");
    expect(formatTalkgroupLabelName(" Same ", "Same", 200)).toBe("Same");
    expect(formatTalkgroupLabelName("", "", 200)).toBe("TGID: 200");
    expect(formatTalkgroupLabelName()).toBe("(Unnamed Talkgroup)");
  });

  it("matches text ignoring case, and keeps everything for a blank query", () => {
    expect(matchingQuery(["Police", "Fire"], " pol ", (s) => s)).toEqual(["Police"]);
    expect(matchingQuery(["Police", "Fire"], "  ", (s) => s)).toEqual(["Police", "Fire"]);
  });
});

describe("searchResultToCall", () => {
  it("fills both id spellings and a name and type for audio without them", () => {
    const result = {
      id: 7,
      systemId: 1,
      talkgroupId: 10,
      audioName: "",
      audioType: "",
      duration: 4860,
    };
    const call = searchResultToCall(result as CallSearchResult);
    expect(call).toMatchObject({ id: 7, system: 1, systemId: 1, talkgroup: 10, talkgroupId: 10 });
    expect(call).toMatchObject({ audioName: "call-7", audioType: "audio/mpeg", duration: 4860 });
  });
});
