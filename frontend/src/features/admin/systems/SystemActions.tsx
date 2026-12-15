import { Download, Settings2, Upload, type LucideIcon } from "lucide-react";
import type { AdminSystem } from "@/types";
import type { CsvEntity } from "./systems";

interface SystemActionsProps {
  system: AdminSystem;
  entity: CsvEntity;
  busy: boolean;
  onSettings: (opener: HTMLElement) => void;
  onImport: (opener: HTMLElement) => void;
  onExport: () => void;
}

interface HeaderButtonProps {
  icon: LucideIcon;
  label: string;
  disabled?: boolean;
  onClick: (opener: HTMLElement) => void;
}

function HeaderButton({ icon: Icon, label, disabled, onClick }: HeaderButtonProps) {
  return (
    <button
      type="button"
      className="btn btn-sm"
      disabled={disabled}
      onClick={(e) => onClick(e.currentTarget)}
    >
      <Icon className="h-4 w-4" aria-hidden="true" />
      {label}
    </button>
  );
}

/** The chosen System's header buttons. Import and Export name what they work on. */
export default function SystemActions(props: SystemActionsProps) {
  const { system, entity } = props;
  const count = entity === "units" ? system.units : system.talkgroups;
  return (
    <div className="flex flex-wrap gap-2 sm:justify-end">
      <HeaderButton icon={Settings2} label="System settings" onClick={props.onSettings} />
      <HeaderButton icon={Upload} label={`Import ${entity}`} onClick={props.onImport} />
      <HeaderButton
        icon={Download}
        label={`Export ${entity}`}
        disabled={props.busy || count === 0}
        onClick={props.onExport}
      />
    </div>
  );
}
