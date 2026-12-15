import type { AdminDirMonitor, AdminSystem, AdminTalkgroup } from "@/types";
import type { RecorderType } from "./monitors";

/** What the form submits: a folder monitor as the admin WebSocket takes it. */
export interface DirMonitorFormValues {
  directory: string;
  type: string;
  mask: string | null;
  extension: string | null;
  frequency: number | null;
  delay: number | null;
  deleteAfter: number;
  usePolling: number;
  disabled: number;
  systemId: number | null;
  talkgroupId: number | null;
}

/** The form's fields, as typed. */
export interface FormState {
  directory: string;
  type: string;
  mask: string;
  extension: string;
  frequency: string;
  /** Seconds, as typed. */
  wait: string;
  deleteAfter: boolean;
  usePolling: boolean;
  enabled: boolean;
  systemId: string;
  talkgroupId: string;
}

/** Changes some of the form's fields. */
export type UpdateForm = (patch: Partial<FormState>) => void;

/** A new monitor: Trunk Recorder, polling, enabled. */
const NEW_MONITOR: FormState = {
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
};

/** The form for a monitor, or for a new one. */
export function fromMonitor(m: AdminDirMonitor | null): FormState {
  if (!m) return { ...NEW_MONITOR };
  return {
    directory: m.directory,
    type: m.type,
    mask: m.mask ?? "",
    extension: m.extension ?? "",
    frequency: text(m.frequency),
    wait: m.delay != null ? String(m.delay / 1000) : "",
    deleteAfter: m.deleteAfter === 1,
    usePolling: m.usePolling === 1,
    enabled: m.disabled === 0,
    systemId: text(m.systemId),
    talkgroupId: text(m.talkgroupId),
  };
}

function text(n: number | null): string {
  return n != null ? String(n) : "";
}

/**
 * The values to save. A field the recorder type does not use is saved as
 * null, and the wait is saved in milliseconds.
 */
export function toValues(form: FormState, type: RecorderType): DirMonitorFormValues {
  const { fields } = type;
  const destination = fields.destination && form.systemId !== "";
  return {
    directory: form.directory.trim(),
    type: form.type,
    mask: when(fields.mask, trimmedOrNull(form.mask)),
    extension: when(fields.extension, trimmedOrNull(form.extension)),
    frequency: when(fields.frequency, numberOrNull(form.frequency)),
    delay: waitMs(form.wait),
    deleteAfter: form.deleteAfter ? 1 : 0,
    usePolling: form.usePolling ? 1 : 0,
    disabled: form.enabled ? 0 : 1,
    systemId: when(destination, numberOrNull(form.systemId)),
    talkgroupId: when(destination, numberOrNull(form.talkgroupId)),
  };
}

/** The value when the recorder uses the field, else null. */
function when<T>(used: boolean, value: T | null): T | null {
  return used ? value : null;
}

function trimmedOrNull(s: string): string | null {
  return s.trim() ? s.trim() : null;
}

function numberOrNull(s: string): number | null {
  return s ? Number(s) : null;
}

/** Seconds as typed, in milliseconds; null when empty or not positive. */
function waitMs(wait: string): number | null {
  const secs = wait ? Number(wait) : NaN;
  return Number.isFinite(secs) && secs > 0 ? Math.round(secs * 1000) : null;
}

/** The systems in their display order. */
export function systemsInOrder(systems: AdminSystem[]): AdminSystem[] {
  return systems.slice().sort((a, b) => a.order - b.order);
}

/** The chosen system's talkgroups in their display order; none without a system. */
export function talkgroupsForSystem(
  talkgroups: AdminTalkgroup[],
  systemId: string,
): AdminTalkgroup[] {
  if (!systemId) return [];
  return talkgroups
    .filter((t) => t.systemId === Number(systemId))
    .sort((a, b) => a.order - b.order);
}

/** A typed folder path as an absolute one: empty is the root. */
export function absolutePath(path: string): string {
  const p = path.trim();
  if (p === "") return "/";
  return p.startsWith("/") ? p : `/${p}`;
}
