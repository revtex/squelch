import { ImportWizard } from "@/features/admin/tools";
import type { AdminSystem, AdminTalkgroup } from "@/types";
import SystemForm from "./SystemForm";
import TalkgroupDetails from "./TalkgroupDetails";
import TalkgroupForm from "./TalkgroupForm";
import { UnitForm } from "./UnitsTab";
import { csvEntityFor } from "./systems";
import type { ViewProps } from "./systemOps";

/** The side panel: whichever form or details the page has open. */
export default function SystemOverlays(props: ViewProps) {
  const { system } = props.page.sel;
  return (
    <>
      <SystemForms {...props} />
      {system && (
        <>
          <ImportOverlay {...props} system={system} />
          <TalkgroupOverlays {...props} system={system} />
          <UnitOverlays {...props} system={system} />
        </>
      )}
    </>
  );
}

interface OverlayProps extends ViewProps {
  system: AdminSystem;
}

/** A new system's form, or the chosen system's settings. */
function SystemForms({ page, ops }: ViewProps) {
  const p = page.panel.selected;
  const { system, systems } = page.sel;
  const common = {
    nextOrder: systems.length,
    busy: page.runner.busy,
    error: page.runner.formError,
    onClose: page.panel.close,
  };
  if (p?.kind === "system-create") {
    return (
      <SystemForm
        {...common}
        system={null}
        onSubmit={(v) => void ops.system.create(v)}
        onDelete={() => undefined}
      />
    );
  }
  if (p?.kind !== "system-edit" || !system) return null;
  return (
    <SystemForm
      {...common}
      key={system.id}
      system={system}
      onSubmit={(v) => void ops.system.update(v)}
      onDelete={ops.system.remove}
    />
  );
}

function ImportOverlay({ page, system }: OverlayProps) {
  if (page.panel.selected?.kind !== "import") return null;
  const done = (summary: string) => {
    page.ctx.toast.success(summary);
    page.panel.close();
  };
  return (
    <ImportWizard
      entity={csvEntityFor(page.sel.tab)}
      system={system}
      onClose={page.panel.close}
      onDone={done}
    />
  );
}

/** A new talkgroup's form, or the open talkgroup's details. */
function TalkgroupOverlays(props: OverlayProps) {
  const p = props.page.panel.selected;
  if (p?.kind === "talkgroup-create") return <NewTalkgroup {...props} />;
  const tg =
    p?.kind === "talkgroup" ? props.page.content.talkgroups.find((t) => t.id === p.id) : null;
  return tg ? <OpenTalkgroup key={tg.id} {...props} talkgroup={tg} /> : null;
}

function NewTalkgroup({ page, ops, system }: OverlayProps) {
  return (
    <TalkgroupForm
      systemId={system.id}
      groups={page.shared.groups}
      tags={page.shared.tags}
      busy={page.runner.busy}
      error={page.runner.formError}
      onSubmit={ops.talkgroups.add}
      onClose={page.panel.close}
    />
  );
}

function OpenTalkgroup({
  page,
  ops,
  system,
  talkgroup: tg,
}: OverlayProps & { talkgroup: AdminTalkgroup }) {
  return (
    <TalkgroupDetails
      systemRowId={system.id}
      systemName={system.label}
      talkgroup={tg}
      groups={page.shared.groups}
      tags={page.shared.tags}
      blocked={page.content.blocked.has(tg.talkgroupId)}
      busy={page.runner.busy}
      error={page.runner.formError}
      onSave={(v) => ops.talkgroups.save(tg, v)}
      onBlock={() => void ops.blocks.block(tg.talkgroupId)}
      onDelete={() => ops.talkgroups.remove(tg)}
      onClose={page.panel.close}
    />
  );
}

/** A new unit's form, or the open unit's. */
function UnitOverlays({ page, ops, system }: OverlayProps) {
  const p = page.panel.selected;
  const unit = p?.kind === "unit" ? page.content.units.find((u) => u.id === p.id) : null;
  if (p?.kind !== "unit-create" && !unit) return null;
  const current = unit ?? null;
  return (
    <UnitForm
      key={current?.id}
      systemId={system.id}
      unit={current}
      busy={page.runner.busy}
      error={page.runner.formError}
      onSubmit={(v) => ops.units.save(current, v)}
      onDelete={current ? () => ops.units.remove(current) : () => undefined}
      onClose={page.panel.close}
    />
  );
}
