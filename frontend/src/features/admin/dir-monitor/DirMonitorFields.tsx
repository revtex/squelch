import { FolderOpen } from "lucide-react";
import { Field, Segmented, SwitchRow } from "@/features/admin/_shell";
import type { AdminSystem, AdminTalkgroup } from "@/types";
import {
  type FormState,
  type UpdateForm,
  systemsInOrder,
  talkgroupsForSystem,
} from "./dirMonitorForm";
import MaskField from "./MaskField";
import { RECORDER_TYPES, recorderType } from "./monitors";

/** What every field needs: the form's id prefix, its values, and a way to change them. */
interface FieldProps {
  id: string;
  form: FormState;
  update: UpdateForm;
}

export interface MonitorFieldsProps extends FieldProps {
  systems: AdminSystem[];
  talkgroups: AdminTalkgroup[];
  creating: boolean;
  onBrowse: () => void;
}

/** The form's fields: only those the chosen recorder type uses. */
export default function MonitorFields(props: MonitorFieldsProps) {
  const { id, form, update } = props;
  const { fields } = recorderType(form.type);
  return (
    <>
      <RecorderPicker {...props} />
      <FolderField {...props} />
      {fields.extension && <ExtensionField {...props} />}
      {fields.destination && <DestinationFields {...props} />}
      {fields.mask && (
        <MaskField id={`${id}-mask`} value={form.mask} onChange={(mask) => update({ mask })} />
      )}
      {fields.frequency && <FrequencyField {...props} />}
      <WaitField {...props} />
      <MonitorSwitches {...props} />
    </>
  );
}

/** A new recorder type starts without a fixed system or talkgroup. */
function RecorderPicker({ form, update }: FieldProps) {
  return (
    <div className="fieldset">
      <span className="fieldset-legend">Recorder</span>
      <Segmented
        label="Recorder"
        options={RECORDER_TYPES.map((t) => ({ id: t.id, label: t.label }))}
        value={form.type}
        onChange={(type) => update({ type, systemId: "", talkgroupId: "" })}
      />
      <p className="label whitespace-normal">{recorderType(form.type).hint}</p>
    </div>
  );
}

function FolderField({ id, form, update, creating, onBrowse }: MonitorFieldsProps) {
  return (
    <Field
      htmlFor={`${id}-dir`}
      label="Folder"
      hint="An absolute path on the server the recorder writes into."
    >
      <div className="join w-full">
        <input
          id={`${id}-dir`}
          type="text"
          className="input join-item w-full font-mono text-sm"
          value={form.directory}
          placeholder="/recordings"
          onChange={(e) => update({ directory: e.target.value })}
          required
          autoFocus={creating}
        />
        <button type="button" className="btn join-item" onClick={onBrowse}>
          <FolderOpen className="h-4 w-4" aria-hidden="true" />
          Browse
        </button>
      </div>
    </Field>
  );
}

function ExtensionField({ id, form, update }: FieldProps) {
  return (
    <Field
      htmlFor={`${id}-ext`}
      label="Only files ending in"
      hint="Without the dot, e.g. wav or mp3. Leave empty to consider every file."
    >
      <input
        id={`${id}-ext`}
        type="text"
        className="input w-full font-mono"
        value={form.extension}
        placeholder={form.type === "trunk-recorder" ? "json" : "wav"}
        onChange={(e) => update({ extension: e.target.value.replace(/^\./, "") })}
      />
    </Field>
  );
}

/** A fixed system, and optionally a talkgroup in it, for every call. */
function DestinationFields(props: MonitorFieldsProps) {
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      <SystemSelect {...props} />
      <TalkgroupSelect {...props} />
    </div>
  );
}

function SystemSelect({ id, form, update, systems }: MonitorFieldsProps) {
  return (
    <Field
      htmlFor={`${id}-sys`}
      label="Send every call to system"
      hint="Leave on “read from the files” when the filenames say which system."
    >
      <select
        id={`${id}-sys`}
        className="select w-full"
        value={form.systemId}
        onChange={(e) => update({ systemId: e.target.value, talkgroupId: "" })}
      >
        <option value="">From filename</option>
        {systemsInOrder(systems).map((s) => (
          <option key={s.id} value={String(s.id)}>
            {s.label}
          </option>
        ))}
      </select>
    </Field>
  );
}

function TalkgroupSelect({ id, form, update, talkgroups }: MonitorFieldsProps) {
  return (
    <Field
      htmlFor={`${id}-tg`}
      label="…and talkgroup"
      hint={form.systemId ? "Optional." : "Pick a system first."}
    >
      <select
        id={`${id}-tg`}
        className="select w-full"
        value={form.talkgroupId}
        disabled={!form.systemId}
        onChange={(e) => update({ talkgroupId: e.target.value })}
      >
        <option value="">From filename</option>
        {talkgroupsForSystem(talkgroups, form.systemId).map((t) => (
          <option key={t.id} value={String(t.id)}>
            {t.label ?? t.talkgroupId} ({t.talkgroupId})
          </option>
        ))}
      </select>
    </Field>
  );
}

function FrequencyField({ id, form, update }: FieldProps) {
  return (
    <Field
      htmlFor={`${id}-freq`}
      label="Frequency, Hz"
      hint="Shown with the calls when the files do not say. Optional."
    >
      <input
        id={`${id}-freq`}
        type="number"
        min={0}
        className="input w-full"
        value={form.frequency}
        placeholder="155325000"
        onChange={(e) => update({ frequency: e.target.value })}
      />
    </Field>
  );
}

const POLL_HINT =
  "How often the folder is scanned. Empty means every 2 seconds; never less than 0.5.";
const WATCH_HINT =
  "How long a file must sit unchanged before it is read, so the recorder can finish writing. Empty means 2 seconds, which is also the least.";

/** The wait means the poll interval when polling, else how long a file must settle. */
function WaitField({ id, form, update }: FieldProps) {
  return (
    <Field
      htmlFor={`${id}-wait`}
      label="Wait before ingest, seconds"
      hint={form.usePolling ? POLL_HINT : WATCH_HINT}
    >
      <input
        id={`${id}-wait`}
        type="number"
        min={form.usePolling ? 0.5 : 2}
        step={0.5}
        className="input w-full"
        value={form.wait}
        placeholder="2"
        onChange={(e) => update({ wait: e.target.value })}
      />
    </Field>
  );
}

function MonitorSwitches({ id, form, update }: FieldProps) {
  return (
    <>
      <SwitchRow
        id={`${id}-poll`}
        label="Poll instead of watching"
        hint="Scan the folder on a timer. Needed for network shares (NFS, CIFS/SMB) and other mounts that do not report new files."
        checked={form.usePolling}
        onChange={(usePolling) => update({ usePolling })}
      />
      <SwitchRow
        id={`${id}-delete`}
        label="Delete the file after import"
        hint="Squelch keeps its own copy of the audio, so the original can go."
        checked={form.deleteAfter}
        onChange={(deleteAfter) => update({ deleteAfter })}
      />
      <SwitchRow
        id={`${id}-enabled`}
        label="Enabled"
        hint="Turn off to stop watching without deleting the monitor."
        checked={form.enabled}
        onChange={(enabled) => update({ enabled })}
      />
    </>
  );
}
