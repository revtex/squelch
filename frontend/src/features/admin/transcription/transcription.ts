import type { ModelDownload, TranscriptionEngine, TranscriptionJob, TranscriptionJobStatus, WhisperModel } from "@/types";

export type Tab = "settings" | "models" | "jobs";

export function tabFrom(raw: string | null): Tab {
  return raw === "models" || raw === "jobs" ? raw : "settings";
}

export const LANGUAGES = [
  { value: "auto", label: "Auto-detect" },
  { value: "en", label: "English" },
  { value: "es", label: "Spanish" },
  { value: "fr", label: "French" },
  { value: "de", label: "German" },
  { value: "it", label: "Italian" },
  { value: "pt", label: "Portuguese" },
  { value: "nl", label: "Dutch" },
  { value: "ja", label: "Japanese" },
  { value: "zh", label: "Chinese" },
  { value: "ko", label: "Korean" },
  { value: "ru", label: "Russian" },
  { value: "ar", label: "Arabic" },
  { value: "pl", label: "Polish" },
  { value: "sv", label: "Swedish" },
] as const;

export type Speed = "fastest" | "fast" | "medium" | "slow";

/** What is known about each catalogue model before it is downloaded. */
export interface CatalogueEntry {
  id: string;
  /** Approximate file size in bytes. */
  bytes: number;
  speed: Speed;
  /** Whether the model marks speaker turns (tinydiarize). */
  speakerTurns: boolean;
  /** English-only models are faster and better at English. */
  englishOnly: boolean;
}

const MB = 1_000_000;
const GB = 1_000_000_000;

/** whisper.cpp / go-whisper public models; sizes are the ggml files on Hugging Face. */
export const GO_WHISPER_CATALOGUE: CatalogueEntry[] = [
  { id: "ggml-tiny", bytes: 78 * MB, speed: "fastest", speakerTurns: false, englishOnly: false },
  { id: "ggml-tiny.en", bytes: 78 * MB, speed: "fastest", speakerTurns: false, englishOnly: true },
  { id: "ggml-base", bytes: 148 * MB, speed: "fastest", speakerTurns: false, englishOnly: false },
  { id: "ggml-base.en", bytes: 148 * MB, speed: "fastest", speakerTurns: false, englishOnly: true },
  { id: "ggml-small", bytes: 488 * MB, speed: "fast", speakerTurns: false, englishOnly: false },
  { id: "ggml-small.en", bytes: 488 * MB, speed: "fast", speakerTurns: false, englishOnly: true },
  { id: "ggml-small.en-tdrz", bytes: 488 * MB, speed: "fast", speakerTurns: true, englishOnly: true },
  { id: "ggml-medium", bytes: 1.5 * GB, speed: "medium", speakerTurns: false, englishOnly: false },
  { id: "ggml-medium.en", bytes: 1.5 * GB, speed: "medium", speakerTurns: false, englishOnly: true },
  { id: "ggml-medium-q5_0", bytes: 539 * MB, speed: "medium", speakerTurns: false, englishOnly: false },
  { id: "ggml-large-v3-turbo", bytes: 1.6 * GB, speed: "medium", speakerTurns: false, englishOnly: false },
  { id: "ggml-large-v3", bytes: 3.1 * GB, speed: "slow", speakerTurns: false, englishOnly: false },
];

/** faster-whisper CT2 models (Systran/faster-whisper-*). Sizes are approximate disk use. */
export const FASTER_WHISPER_CATALOGUE: CatalogueEntry[] = [
  { id: "tiny", bytes: 75 * MB, speed: "fastest", speakerTurns: false, englishOnly: false },
  { id: "tiny.en", bytes: 75 * MB, speed: "fastest", speakerTurns: false, englishOnly: true },
  { id: "base", bytes: 145 * MB, speed: "fastest", speakerTurns: false, englishOnly: false },
  { id: "base.en", bytes: 145 * MB, speed: "fastest", speakerTurns: false, englishOnly: true },
  { id: "small", bytes: 484 * MB, speed: "fast", speakerTurns: false, englishOnly: false },
  { id: "small.en", bytes: 484 * MB, speed: "fast", speakerTurns: false, englishOnly: true },
  { id: "medium", bytes: 1.5 * GB, speed: "medium", speakerTurns: false, englishOnly: false },
  { id: "medium.en", bytes: 1.5 * GB, speed: "medium", speakerTurns: false, englishOnly: true },
  { id: "large-v3", bytes: 3.0 * GB, speed: "slow", speakerTurns: false, englishOnly: false },
  { id: "large-v3-turbo", bytes: 1.6 * GB, speed: "medium", speakerTurns: false, englishOnly: false },
];

/** @deprecated Use GO_WHISPER_CATALOGUE; kept for older imports. */
export const CATALOGUE = GO_WHISPER_CATALOGUE;

export function catalogueFor(id: string, engine: TranscriptionEngine = ""): CatalogueEntry | undefined {
  const primary = engine === "faster-whisper" ? FASTER_WHISPER_CATALOGUE : GO_WHISPER_CATALOGUE;
  const secondary = engine === "faster-whisper" ? GO_WHISPER_CATALOGUE : FASTER_WHISPER_CATALOGUE;
  return primary.find((c) => c.id === id) ?? secondary.find((c) => c.id === id);
}

/** Whether a model id marks speaker turns; unknown models are judged by name. */
export function supportsSpeakerTurns(id: string): boolean {
  return catalogueFor(id)?.speakerTurns ?? id.includes("tdrz");
}

/** Display model: prefer what the sidecar reports when settings still hold a stale alias. */
export function displayModel(settingsModel: string, sidecarModel: string | undefined): string {
  if (sidecarModel && settingsModel && sidecarModel !== settingsModel) {
    // Compat fronts often keep a ggml-* setting while serving a CT2 id.
    if (settingsModel.startsWith("ggml-") && !sidecarModel.startsWith("ggml-")) {
      return sidecarModel;
    }
  }
  return sidecarModel || settingsModel || "";
}

/** Banner / toast fragment naming the engine (and version when useful). */
export function engineLabel(engine: TranscriptionEngine | undefined, version: string): string {
  if (engine === "faster-whisper") {
    return version ? `faster-whisper ${version}` : "faster-whisper";
  }
  if (engine === "go-whisper") {
    return version ? `go-whisper ${version}` : "go-whisper";
  }
  return version ? `sidecar ${version}` : "";
}

export type ModelState = "active" | "downloaded" | "downloading" | "available";

export interface ModelRow extends CatalogueEntry {
  state: ModelState;
  download?: ModelDownload;
  /** Selected in settings but not on the sidecar: calls would fail. */
  missing?: boolean;
}

/** The catalogue merged with what the sidecar has and is fetching. */
export function modelRows(
  downloaded: WhisperModel[] | undefined,
  downloads: ModelDownload[] | undefined,
  activeId: string,
  engine: TranscriptionEngine = "",
  opts?: { includeAvailable?: boolean },
): ModelRow[] {
  const catalogue = engine === "faster-whisper" ? FASTER_WHISPER_CATALOGUE : GO_WHISPER_CATALOGUE;
  const includeAvailable = opts?.includeAvailable ?? true;
  const have = new Map((downloaded ?? []).map((m) => [m.id, m]));
  const fetching = new Map((downloads ?? []).map((d) => [d.model, d]));
  const ids = new Set<string>([...(includeAvailable ? catalogue.map((c) => c.id) : []), ...have.keys(), ...fetching.keys()]);
  // Always surface the configured active id even when the catalogue differs.
  if (activeId) ids.add(activeId);
  const rows: ModelRow[] = [];
  for (const id of ids) {
    const cat = catalogueFor(id, engine) ?? {
      id,
      bytes: 0,
      speed: "medium" as const,
      speakerTurns: id.includes("tdrz"),
      englishOnly: id.includes(".en"),
    };
    let state: ModelState = "available";
    if (fetching.has(id)) state = "downloading";
    else if (id === activeId && have.has(id)) state = "active";
    else if (have.has(id)) state = "downloaded";
    const missing = id === activeId && state === "available";
    rows.push({ ...cat, state, download: fetching.get(id), missing });
  }
  const order: Record<ModelState, number> = { active: 0, downloading: 1, downloaded: 2, available: 3 };
  return rows.sort(
    (a, b) => Number(b.missing ?? false) - Number(a.missing ?? false) || order[a.state] - order[b.state] || a.bytes - b.bytes || a.id.localeCompare(b.id),
  );
}

export function formatModelSize(bytes: number): string {
  if (!bytes) return "—";
  if (bytes >= GB) return `${(bytes / GB).toFixed(1)} GB`;
  return `${Math.round(bytes / MB)} MB`;
}

/** "1.8 s" for a duration in milliseconds. */
export function formatSecs(ms: number): string {
  if (!ms) return "—";
  return `${(ms / 1000).toFixed(1)} s`;
}

/** "0:48" for a call length in milliseconds. */
export function formatCallLength(ms: number): string {
  const s = Math.round(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

export function jobTitle(j: TranscriptionJob): string {
  const tg = j.talkgroupLabel || (j.talkgroupNumber != null ? `TG ${j.talkgroupNumber}` : j.systemLabel);
  return `${tg} · ${formatCallLength(j.callDurationMs)}`;
}

export const JOB_STATUS_LABEL: Record<TranscriptionJobStatus, string> = {
  queued: "queued",
  done: "done",
  failed: "failed",
  skipped: "skipped",
};

/** Queued jobs older than this are treated as stuck and can be retried. */
export const STUCK_QUEUED_AFTER_SEC = 15 * 60;

/** Failed and skipped always; queued only after it has sat long enough to look stuck. */
export function isRetryableJob(j: TranscriptionJob, nowSec = Math.floor(Date.now() / 1000)): boolean {
  if (j.status === "failed" || j.status === "skipped") return true;
  if (j.status === "queued") return nowSec - j.createdAt >= STUCK_QUEUED_AFTER_SEC;
  return false;
}

/** The queue's direction, from two readings a few seconds apart. */
export function queueTrend(now: number, before: number | null): "growing" | "shrinking" | "steady" {
  if (before == null || now === before) return "steady";
  return now > before ? "growing" : "shrinking";
}
