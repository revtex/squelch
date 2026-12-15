import { useCallback, useEffect, useId, useState } from "react";
import { DetailsPanel, useNavigationGuard } from "@/features/admin/_shell";
import type { AdminDirMonitor, AdminSystem, AdminTalkgroup } from "@/types";
import MonitorFields from "./DirMonitorFields";
import { type DirMonitorFormValues, type FormState, fromMonitor, toValues } from "./dirMonitorForm";
import FolderBrowser from "./FolderBrowser";
import { recorderType } from "./monitors";

export type { DirMonitorFormValues } from "./dirMonitorForm";

export interface DirMonitorFormProps {
  monitor: AdminDirMonitor | null;
  systems: AdminSystem[];
  talkgroups: AdminTalkgroup[];
  busy: boolean;
  error: string | null;
  onSubmit: (values: DirMonitorFormValues) => void;
  onClose: () => void;
}

/** Create or edit a folder monitor, with a folder browser and a mask tester. */
export default function DirMonitorForm(props: DirMonitorFormProps) {
  const state = useMonitorForm(props.monitor);
  const [step, setStep] = useState<"form" | "browse">("form");
  if (step === "browse") {
    const pick = (directory: string) => {
      state.update({ directory });
      setStep("form");
    };
    return (
      <FolderBrowser
        start={state.form.directory}
        onPick={pick}
        onBack={() => setStep("form")}
        onClose={props.onClose}
      />
    );
  }
  return <MonitorFormPanel {...props} state={state} onBrowse={() => setStep("browse")} />;
}

type MonitorFormState = ReturnType<typeof useMonitorForm>;

/**
 * The form's values. Unsaved changes hold navigation away until the form
 * is submitted.
 */
function useMonitorForm(monitor: AdminDirMonitor | null) {
  const [form, setForm] = useState<FormState>(() => fromMonitor(monitor));
  const [dirty, setDirty] = useState(false);
  const { setGuard } = useNavigationGuard();

  useEffect(() => {
    setGuard(dirty ? () => true : null);
    return () => setGuard(null);
  }, [dirty, setGuard]);

  const update = useCallback((patch: Partial<FormState>) => {
    setForm((f) => ({ ...f, ...patch }));
    setDirty(true);
  }, []);

  return { form, update, saved: () => setDirty(false) };
}

interface MonitorFormPanelProps extends DirMonitorFormProps {
  state: MonitorFormState;
  onBrowse: () => void;
}

function MonitorFormPanel(props: MonitorFormPanelProps) {
  const id = useId();
  const formId = `${id}-form`;
  return (
    <DetailsPanel
      {...panelText(props.monitor)}
      size="wide"
      onClose={props.onClose}
      footer={<FormFooter {...props} formId={formId} />}
    >
      <FormBody {...props} id={id} formId={formId} />
    </DetailsPanel>
  );
}

/** The fields, and the server's error from the last save. */
function FormBody(props: MonitorFormPanelProps & { id: string; formId: string }) {
  const { monitor, state, error, onSubmit } = props;
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    state.saved();
    onSubmit(toValues(state.form, recorderType(state.form.type)));
  };
  return (
    <form id={props.formId} onSubmit={submit} className="space-y-4">
      {error && (
        <div role="alert" className="alert alert-error">
          {error}
        </div>
      )}
      <MonitorFields
        {...props}
        form={state.form}
        update={state.update}
        creating={monitor === null}
      />
    </form>
  );
}

function panelText(monitor: AdminDirMonitor | null) {
  if (monitor === null) {
    return {
      title: "New folder monitor",
      subtitle: "Watch a folder on the server and import the recordings that land in it.",
    };
  }
  return {
    title: `Edit ${monitor.directory}`,
    titleClassName: "font-mono break-all",
    subtitle: "Saving restarts the monitor.",
  };
}

function FormFooter({ monitor, busy, onClose, formId }: DirMonitorFormProps & { formId: string }) {
  return (
    <>
      <button type="button" className="btn btn-ghost" onClick={onClose} disabled={busy}>
        Cancel
      </button>
      <button type="submit" form={formId} className="btn btn-primary" disabled={busy}>
        {busy && <span className="loading loading-spinner loading-xs" />}
        {monitor === null ? "Add monitor" : "Save"}
      </button>
    </>
  );
}
