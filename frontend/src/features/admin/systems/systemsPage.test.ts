import { describe, it, expect } from "vitest";
import type { AdminSystem, AdminTalkgroup } from "@/types";
import {
  activityLine,
  autoCreateOn,
  defaultSystemId,
  exportFileName,
  linkedSystemId,
  moveId,
  numberParam,
  orderChanged,
  shownInOrder,
  tabCount,
} from "./systemsPage";

const sys = (id: number, extra: Partial<AdminSystem> = {}) =>
  ({
    id,
    label: `S${id}`,
    talkgroups: 3,
    units: 1,
    blocked: [7, 8],
    calls24h: 1,
    lastCall: null,
    ...extra,
  }) as AdminSystem;

describe("numberParam", () => {
  it.each([
    [null, null],
    ["", null],
    ["12", 12],
    ["-3", -3],
    ["1.5", null],
    ["x", null],
  ])("reads %j as %j", (raw, want) => {
    expect(numberParam(raw)).toBe(want);
  });
});

describe("linkedSystemId", () => {
  const talkgroups = [
    { systemId: 1, groupId: 5, tagId: null },
    { systemId: 2, groupId: 6, tagId: 9 },
    { systemId: 3, groupId: 6, tagId: null },
  ] as AdminTalkgroup[];

  it("finds the first system using the group or the tag", () => {
    expect(linkedSystemId(talkgroups, { group: 6, tag: null })).toBe(2);
    expect(linkedSystemId(talkgroups, { group: null, tag: 9 })).toBe(2);
    expect(linkedSystemId(talkgroups, { group: 5, tag: 9 })).toBe(1);
  });

  it("is null when nothing uses it or nothing has loaded", () => {
    expect(linkedSystemId(talkgroups, { group: 99, tag: null })).toBeNull();
    expect(linkedSystemId(undefined, { group: 6, tag: null })).toBeNull();
    expect(linkedSystemId(talkgroups, { group: null, tag: null })).toBeNull();
  });
});

describe("defaultSystemId", () => {
  it("picks the first system only on a desktop", () => {
    expect(defaultSystemId(true, [sys(4), sys(2)])).toBe(4);
    expect(defaultSystemId(false, [sys(4)])).toBeNull();
    expect(defaultSystemId(true, [])).toBeNull();
  });
});

describe("tabCount", () => {
  it("counts each tab's rows", () => {
    expect(tabCount(sys(1), "talkgroups")).toBe(3);
    expect(tabCount(sys(1), "units")).toBe(1);
    expect(tabCount(sys(1), "blocked")).toBe(2);
  });
});

describe("reordering", () => {
  const systems = [sys(1), sys(2), sys(3)];

  it("shows the arranged order, skipping ids no longer listed", () => {
    expect(shownInOrder(systems, null)).toBe(systems);
    expect(shownInOrder(systems, [3, 9, 1, 2]).map((s) => s.id)).toEqual([3, 1, 2]);
  });

  it("moves one place, and not past either end", () => {
    const ids = [1, 2, 3];
    expect(moveId(ids, 2, -1)).toEqual([2, 1, 3]);
    expect(moveId(ids, 2, 1)).toEqual([1, 3, 2]);
    expect(moveId(ids, 1, -1)).toBeNull();
    expect(moveId(ids, 3, 1)).toBeNull();
    expect(moveId(ids, 9, 1)).toBeNull();
    expect(ids).toEqual([1, 2, 3]);
  });

  it("saves only an order that changed", () => {
    expect(orderChanged(null, systems)).toBe(false);
    expect(orderChanged([1, 2, 3], systems)).toBe(false);
    expect(orderChanged([2, 1, 3], systems)).toBe(true);
  });
});

describe("text", () => {
  it("makes a safe export file name", () => {
    expect(exportFileName(sys(1, { label: "County P25 / North" }), "units")).toBe(
      "County_P25_North-units.csv",
    );
  });

  it("sums up a system's activity", () => {
    expect(activityLine(sys(1))).toBe("3 talkgroups · 1 unit · no calls yet · 1 call in 24 h");
    expect(activityLine(sys(1, { calls24h: 1200 }))).toMatch(/· 1,200 calls in 24 h$/);
  });

  it("reads the auto-create setting, on unless set to anything else", () => {
    expect(autoCreateOn(undefined)).toBe(true);
    expect(autoCreateOn([{ key: "autoPopulateSystems", value: "false" }])).toBe(false);
    expect(autoCreateOn([{ key: "other", value: "false" }])).toBe(true);
  });
});
