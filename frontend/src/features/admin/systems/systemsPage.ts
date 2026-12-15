import { formatAgo, plural } from "@/features/admin/_shell";
import type { AdminSystem, AdminTalkgroup } from "@/types";
import type { CsvEntity, Tab } from "./systems";

/** What the page's side panel shows. */
export type Panel =
  | { kind: "system-create" }
  | { kind: "system-edit" }
  | { kind: "import" }
  | { kind: "talkgroup"; id: number }
  | { kind: "talkgroup-create" }
  | { kind: "unit"; id: number }
  | { kind: "unit-create" };

export const TABS: { id: Tab; label: string }[] = [
  { id: "talkgroups", label: "Talkgroups" },
  { id: "units", label: "Units" },
  { id: "blocked", label: "Blocked talkgroups" },
];

/** A `?group=` or `?tag=` link from the Groups & tags page. */
export interface LabelLink {
  group: number | null;
  tag: number | null;
}

/** A whole number from the address, or null. */
export function numberParam(v: string | null): number | null {
  if (v == null || v === "") return null;
  const n = Number(v);
  return Number.isInteger(n) ? n : null;
}

export function messageOf(e: unknown, fallback: string): string {
  return e instanceof Error && e.message ? e.message : fallback;
}

/** The system of the first talkgroup that uses the linked group or tag. */
export function linkedSystemId(
  talkgroups: AdminTalkgroup[] | undefined,
  link: LabelLink,
): number | null {
  const uses = (t: AdminTalkgroup) =>
    (link.group != null && t.groupId === link.group) || (link.tag != null && t.tagId === link.tag);
  return (talkgroups ?? []).find(uses)?.systemId ?? null;
}

/** On a desktop the first system is chosen when none is; on a phone, none. */
export function defaultSystemId(desktop: boolean, systems: AdminSystem[]): number | null {
  return desktop && systems.length > 0 ? systems[0].id : null;
}

/** How many rows a tab holds. */
export function tabCount(system: AdminSystem, tab: Tab): number {
  if (tab === "talkgroups") return system.talkgroups;
  if (tab === "units") return system.units;
  return system.blocked.length;
}

/** The systems in the order being arranged, or as saved when not reordering. */
export function shownInOrder(systems: AdminSystem[], order: number[] | null): AdminSystem[] {
  if (!order) return systems;
  return order.map((id) => systems.find((s) => s.id === id)).filter((s): s is AdminSystem => !!s);
}

/** The ids with id moved one place up (-1) or down (1); null at either end. */
export function moveId(ids: number[], id: number, dir: -1 | 1): number[] | null {
  const i = ids.indexOf(id);
  const j = i + dir;
  if (i < 0 || j < 0 || j >= ids.length) return null;
  const next = ids.slice();
  [next[i], next[j]] = [next[j], next[i]];
  return next;
}

/** Whether the arranged order differs from the saved one. */
export function orderChanged(order: number[] | null, systems: AdminSystem[]): order is number[] {
  return order !== null && order.join() !== systems.map((s) => s.id).join();
}

/** The export's file name: the system's label, made safe, and what it holds. */
export function exportFileName(system: AdminSystem, entity: CsvEntity): string {
  return `${system.label.replace(/[^\w-]+/g, "_")}-${entity}.csv`;
}

/** "3 talkgroups · 2 units · last call 5 min ago · 12 calls in 24 h". */
export function activityLine(system: AdminSystem): string {
  const last = system.lastCall ? `last call ${formatAgo(system.lastCall)}` : "no calls yet";
  const calls = `${system.calls24h.toLocaleString()} ${system.calls24h === 1 ? "call" : "calls"}`;
  return `${plural(system.talkgroups, "talkgroup")} · ${plural(system.units, "unit")} · ${last} · ${calls} in 24 h`;
}

/** Whether the "Create systems from uploads" setting is on; it is by default. */
export function autoCreateOn(settings: { key: string; value: string }[] | undefined): boolean {
  return (settings?.find((x) => x.key === "autoPopulateSystems")?.value ?? "true") === "true";
}
