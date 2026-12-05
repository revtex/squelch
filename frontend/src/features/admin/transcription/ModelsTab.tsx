import { useCallback, useState } from "react";
import { Download } from "lucide-react";
import {
  InlineConfirm,
  useCancelModelDownloadMutation,
  useToast,
  useTranscriptionDeleteMutation,
  useTranscriptionDownloadMutation,
  useUpdateConfigMutation,
} from "@/features/admin/_shell";
import type { TranscriptionEngine, TranscriptionModelsResponse } from "@/types";
import { displayModel, formatModelSize, modelRows, type ModelRow } from "./transcription";
import { useModelDownloads, type DownloadOutcome } from "./useModelDownloads";

export interface ModelsTabProps {
  data: TranscriptionModelsResponse | undefined;
  loading: boolean;
  error: string | null;
  activeModel: string;
  engine: TranscriptionEngine;
  /** When false, Download/Delete are hidden (single-model faster-whisper fronts). */
  canManageModels: boolean;
  sidecarModel: string;
  transcribing: boolean;
  onChanged: () => void;
}

function stateBadge(row: ModelRow) {
  switch (row.state) {
    case "active":
      return <span className="badge badge-success">active</span>;
    case "downloaded":
      return <span className="badge badge-neutral">downloaded</span>;
    case "downloading":
      return <span className="badge badge-warning">downloading</span>;
    default:
      return row.missing ? (
        <span className="badge badge-warning">selected, not downloaded</span>
      ) : (
        <span className="text-base-content-dim">available</span>
      );
  }
}

/** The models the sidecar has and could fetch, with what each one costs. */
export default function ModelsTab({
  data,
  loading,
  error,
  activeModel,
  engine,
  canManageModels,
  sidecarModel,
  transcribing,
  onChanged,
}: ModelsTabProps) {
  const toast = useToast();
  const [download] = useTranscriptionDownloadMutation();
  const [cancel] = useCancelModelDownloadMutation();
  const [remove] = useTranscriptionDeleteMutation();
  const [updateConfig] = useUpdateConfigMutation();
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);

  const onEnd = useCallback(
    (o: DownloadOutcome) => {
      if (o.outcome === "done") toast.success(`Downloaded ${o.model}.`);
      else if (o.outcome === "cancelled") toast.info(`Stopped downloading ${o.model}.`);
      else toast.error(`Download of ${o.model} failed: ${o.error ?? "unknown error"}`);
      onChanged();
    },
    [toast, onChanged],
  );
  const progress = useModelDownloads(data?.downloads, onEnd);
  // When the sidecar cannot install models, only show what it already has
  // (plus the active/settings row) so the CT2 catalogue does not look downloadable.
  const rows = modelRows(data?.models, [...progress.values()], activeModel, engine, {
    includeAvailable: canManageModels,
  });
  const shownModel = displayModel(activeModel, sidecarModel);

  const run = async (model: string, work: () => Promise<void>, fallback: string) => {
    setBusy(model);
    try {
      await work();
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : fallback);
    } finally {
      setBusy(null);
    }
  };

  const use = (model: string) =>
    run(
      model,
      async () => {
        await updateConfig([{ key: "transcriptionModel", value: model }]).unwrap();
        toast.success(`${model} is now in use.`);
        onChanged();
      },
      "The model could not be selected.",
    );
  const fetch = (model: string) =>
    run(
      model,
      async () => {
        const r = await download({ model }).unwrap();
        if (r.started) toast.info(`Downloading ${model}; it continues if you leave this page.`);
      },
      "The download could not start.",
    );
  const stop = (model: string) => run(model, async () => void (await cancel({ model }).unwrap()), "The download could not be stopped.");
  const del = (model: string) =>
    run(
      model,
      async () => {
        await remove({ id: model }).unwrap();
        setConfirmDelete(null);
        toast.success(`Deleted ${model}.`);
        onChanged();
      },
      "The model could not be deleted.",
    );

  if (error) {
    return (
      <p role="alert" className="alert alert-warning">
        The model list could not be read: {error}. Check the URL under Settings.
      </p>
    );
  }

  return (
    <div className="space-y-3">
      {engine === "faster-whisper" && (
        <p className="text-sm text-base-content-dim">
          Connected engine: <span className="font-medium text-base-content">faster-whisper</span>
          {shownModel ? (
            <>
              {" "}
              · live model <span className="font-mono text-base-content">{shownModel}</span>
            </>
          ) : null}
          {!canManageModels
            ? " · this sidecar loads one model (set WHISPER_MODEL on the container, or use the in-repo faster-whisper image to download from Admin)."
            : " · download CT2 models below, then Use to select one."}
        </p>
      )}
      <div className="overflow-x-auto rounded-lg border border-admin-line bg-base-200">
        <table className="table">
          <caption className="sr-only">Models</caption>
          <thead>
            <tr>
              <th>Model</th>
              <th>Size</th>
              <th className="hidden sm:table-cell">Speed</th>
              <th className="hidden sm:table-cell">Speaker turns</th>
              <th>Status</th>
              <th>
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {loading && !data && (
              <tr>
                <td colSpan={6} className="text-center text-base-content-dim">
                  Loading…
                </td>
              </tr>
            )}
            {rows.map((row) => {
              const isBusy = busy === row.id;
              return (
                <tr key={row.id}>
                  <td className="font-mono">{row.id}</td>
                  <td>{formatModelSize(row.bytes)}</td>
                  <td className="hidden sm:table-cell">{row.bytes ? row.speed : "—"}</td>
                  <td className="hidden sm:table-cell">{row.speakerTurns ? "yes" : "no"}</td>
                  <td>
                    {row.state === "downloading" && row.download ? (
                      <span className="flex flex-col gap-1.5">
                        <span className="badge badge-warning tabular-nums">
                          downloading {Math.round(row.download.percent)}%
                        </span>
                        <progress
                          className="progress progress-warning h-1.5 w-28"
                          value={row.download.percent}
                          max={100}
                          aria-label={`Downloading ${row.id}`}
                        />
                      </span>
                    ) : (
                      stateBadge(row)
                    )}
                  </td>
                  <td className="text-end">
                    {confirmDelete === row.id ? (
                      <InlineConfirm
                        title={`Delete ${row.id}?`}
                        text="The file is removed from the sidecar; you can download it again later."
                        button="Delete"
                        danger
                        busy={isBusy}
                        onCancel={() => setConfirmDelete(null)}
                        onConfirm={() => void del(row.id)}
                      />
                    ) : row.state === "active" ? (
                      <span className="text-xs text-base-content-dim">{transcribing ? "in use" : "selected"}</span>
                    ) : row.state === "downloaded" ? (
                      <span className="inline-flex gap-1">
                        <button type="button" className="btn btn-sm" disabled={isBusy} onClick={() => void use(row.id)}>
                          Use
                        </button>
                        {canManageModels && (
                          <button
                            type="button"
                            className="btn btn-sm btn-ghost text-error"
                            aria-label={`Delete ${row.id}`}
                            disabled={isBusy}
                            onClick={() => setConfirmDelete(row.id)}
                          >
                            Delete
                          </button>
                        )}
                      </span>
                    ) : row.state === "downloading" ? (
                      <button type="button" className="btn btn-sm btn-ghost" disabled={isBusy} onClick={() => void stop(row.id)}>
                        Cancel
                      </button>
                    ) : canManageModels ? (
                      <button type="button" className="btn btn-sm" disabled={isBusy} onClick={() => void fetch(row.id)}>
                        <Download className="h-3.5 w-3.5" aria-hidden="true" />
                        Download
                      </button>
                    ) : row.missing ? (
                      <button type="button" className="btn btn-sm" disabled={isBusy} onClick={() => void use(row.id)}>
                        Use
                      </button>
                    ) : (
                      <span className="text-xs text-base-content-dim">—</span>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="text-xs text-base-content-dim">
        {engine === "faster-whisper"
          ? "Sizes are approximate CT2 footprints; speed is relative and depends on the sidecar's CPU."
          : "Sizes are the model files; speed is relative and depends on the sidecar's CPU. Downloads continue if you leave this page."}
      </p>
    </div>
  );
}
