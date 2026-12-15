import { describe, it, expect } from "vitest";
import type { AdminDirMonitor, AdminSystem, AdminTalkgroup } from "@/types";
import {
  absolutePath,
  fromMonitor,
  systemsInOrder,
  talkgroupsForSystem,
  toValues,
} from "./dirMonitorForm";
import { recorderType } from "./monitors";

const monitor = {
  id: 3,
  directory: "/mnt/nas/proscan",
  type: "default",
  mask: "#DATE_#TG",
  extension: "wav",
  frequency: 155325000,
  delay: 2500,
  deleteAfter: 1,
  usePolling: 0,
  disabled: 1,
  systemId: 2,
  talkgroupId: 10,
} as AdminDirMonitor;

describe("fromMonitor", () => {
  it("starts a new monitor as an enabled, polling Trunk Recorder", () => {
    expect(fromMonitor(null)).toEqual({
      directory: "",
      type: "trunk-recorder",
      mask: "",
      extension: "",
      frequency: "",
      wait: "",
      deleteAfter: false,
      usePolling: true,
      enabled: true,
      systemId: "",
      talkgroupId: "",
    });
  });

  it("shows a monitor's wait in seconds and its flags as switches", () => {
    expect(fromMonitor(monitor)).toEqual({
      directory: "/mnt/nas/proscan",
      type: "default",
      mask: "#DATE_#TG",
      extension: "wav",
      frequency: "155325000",
      wait: "2.5",
      deleteAfter: true,
      usePolling: false,
      enabled: false,
      systemId: "2",
      talkgroupId: "10",
    });
  });
});

describe("toValues", () => {
  it("round-trips a monitor whose recorder uses every field", () => {
    const { id: _id, ...saved } = monitor;
    expect(toValues(fromMonitor(monitor), recorderType("default"))).toEqual(saved);
  });

  it("drops the fields the recorder does not use", () => {
    const form = { ...fromMonitor(monitor), type: "trunk-recorder" };
    expect(toValues(form, recorderType("trunk-recorder"))).toMatchObject({
      mask: null,
      extension: "wav",
      frequency: null,
      systemId: null,
      talkgroupId: null,
    });
  });

  it("trims text and saves empty text as null", () => {
    const form = {
      ...fromMonitor(null),
      type: "default",
      directory: "  /rec ",
      mask: "  ",
      extension: " mp3 ",
    };
    expect(toValues(form, recorderType("default"))).toMatchObject({
      directory: "/rec",
      mask: null,
      extension: "mp3",
    });
  });

  it("keeps a talkgroup only with its system", () => {
    const form = { ...fromMonitor(monitor), systemId: "" };
    expect(toValues(form, recorderType("default"))).toMatchObject({
      systemId: null,
      talkgroupId: null,
    });
    const noTalkgroup = { ...fromMonitor(monitor), talkgroupId: "" };
    expect(toValues(noTalkgroup, recorderType("default"))).toMatchObject({
      systemId: 2,
      talkgroupId: null,
    });
  });

  it.each([
    ["", null],
    ["0", null],
    ["-1", null],
    ["abc", null],
    ["0.5", 500],
    ["3.25", 3250],
  ])("saves a wait of %j seconds as %j ms", (wait, delay) => {
    expect(toValues({ ...fromMonitor(null), wait }, recorderType("trunk-recorder")).delay).toBe(
      delay,
    );
  });
});

describe("ordering", () => {
  const systems = [
    { id: 1, label: "B", order: 2 },
    { id: 2, label: "A", order: 1 },
  ] as AdminSystem[];
  const talkgroups = [
    { id: 10, systemId: 2, order: 5 },
    { id: 11, systemId: 1, order: 0 },
    { id: 12, systemId: 2, order: 1 },
  ] as AdminTalkgroup[];

  it("orders systems without changing the list it was given", () => {
    expect(systemsInOrder(systems).map((s) => s.id)).toEqual([2, 1]);
    expect(systems.map((s) => s.id)).toEqual([1, 2]);
  });

  it("lists only the chosen system's talkgroups, in order", () => {
    expect(talkgroupsForSystem(talkgroups, "2").map((t) => t.id)).toEqual([12, 10]);
    expect(talkgroupsForSystem(talkgroups, "")).toEqual([]);
  });
});

describe("absolutePath", () => {
  it.each([
    ["", "/"],
    ["  ", "/"],
    ["mnt/nas", "/mnt/nas"],
    [" /mnt ", "/mnt"],
  ])("reads %j as %j", (typed, path) => {
    expect(absolutePath(typed)).toBe(path);
  });
});
