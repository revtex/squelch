import { Download, Upload, type LucideIcon } from "lucide-react";
import { ENTITY_LABEL, type ImportEntity } from "./tools";

interface RowActionsProps {
  entity: ImportEntity;
  importDisabled: boolean;
  /** The entity being exported now, if any; every Export waits for it. */
  exporting: ImportEntity | null;
  /** Export takes every System's rows, as no System is picked. */
  exportAll: boolean;
  onImport: (opener: HTMLElement) => void;
  onExport: () => void;
}

interface RowButtonProps {
  icon: LucideIcon;
  /** The visible text, and the accessible name that also says which data. */
  text: string;
  name: string;
  disabled: boolean;
  onClick: (opener: HTMLElement) => void;
}

function RowButton({ icon: Icon, text, name, disabled, onClick }: RowButtonProps) {
  return (
    <button
      type="button"
      className="btn btn-sm"
      aria-label={name}
      disabled={disabled}
      onClick={(e) => onClick(e.currentTarget)}
    >
      <Icon className="h-4 w-4" aria-hidden="true" />
      {text}
    </button>
  );
}

/** "Export", "Export all" or "Exporting…", and the accessible name that says of what. */
function exportLabels(props: RowActionsProps): { text: string; name: string } {
  const noun = ENTITY_LABEL[props.entity];
  if (props.exporting === props.entity) return { text: "Exporting…", name: `Exporting ${noun}…` };
  if (props.exportAll) return { text: "Export all", name: `Export all ${noun}` };
  return { text: "Export", name: `Export ${noun}` };
}

/** A radio-data row's Import and Export, each named for its data so the four rows differ. */
export default function RowActions(props: RowActionsProps) {
  const noun = ENTITY_LABEL[props.entity];
  return (
    <div className="flex flex-wrap items-center gap-2">
      <RowButton
        icon={Upload}
        text="Import"
        name={`Import ${noun}`}
        disabled={props.importDisabled}
        onClick={props.onImport}
      />
      <RowButton
        icon={Download}
        {...exportLabels(props)}
        disabled={props.exporting != null}
        onClick={props.onExport}
      />
    </div>
  );
}
