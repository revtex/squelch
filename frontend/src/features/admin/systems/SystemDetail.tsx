import { ChevronLeft } from "lucide-react";
import { COUNT } from "@/features/admin/_shell";
import type { AdminSystem } from "@/types";
import BlockedTab from "./BlockedTab";
import SystemActions from "./SystemActions";
import TalkgroupsTab from "./TalkgroupsTab";
import UnitsTab from "./UnitsTab";
import { csvEntityFor, ledCss } from "./systems";
import type { ViewProps } from "./systemOps";
import { activityLine, tabCount, TABS } from "./systemsPage";

interface DetailProps extends ViewProps {
  system: AdminSystem;
}

/** The chosen system: its header and actions, and its tabs. */
export default function SystemDetail(props: DetailProps) {
  const { page, system } = props;
  return (
    <section aria-label={system.label} className="flex min-w-0 flex-col gap-3.5">
      {!page.desktop && (
        <button
          type="button"
          className="btn btn-ghost btn-sm self-start"
          onClick={() => page.nav.selectSystem(null)}
        >
          <ChevronLeft className="h-4 w-4" aria-hidden="true" />
          All systems
        </button>
      )}
      <SystemHeader {...props} />
      <SystemTabs {...props} />
      {page.sel.tab === "talkgroups" && <TalkgroupsView {...props} />}
      {page.sel.tab === "units" && <UnitsView {...props} />}
      {page.sel.tab === "blocked" && <BlockedView {...props} />}
    </section>
  );
}

function SystemHeader({ page, ops, system }: DetailProps) {
  const { openForm } = page.nav;
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
      <div className="min-w-0 sm:flex-1">
        <h2 className="flex min-w-0 items-center gap-2 text-lg">
          <span
            className="h-2.5 w-2.5 shrink-0 rounded-full"
            style={{ backgroundColor: ledCss(system.led) }}
            aria-hidden="true"
          />
          <span className="truncate font-semibold">{system.label}</span>{" "}
          <span className="shrink-0 font-normal text-base-content-dim">
            · system {system.systemId}
          </span>
        </h2>
        <p className="mt-0.5 text-xs text-base-content-dim">{activityLine(system)}</p>
      </div>
      <SystemActions
        system={system}
        entity={csvEntityFor(page.sel.tab)}
        busy={page.runner.busy}
        onSettings={(opener) => openForm({ kind: "system-edit" }, opener)}
        onImport={(opener) => openForm({ kind: "import" }, opener)}
        onExport={ops.exportCsv}
      />
    </div>
  );
}

function SystemTabs({ page, system }: DetailProps) {
  const { tab } = page.sel;
  return (
    <div role="tablist" aria-label="System contents" className="tabs tabs-border">
      {TABS.map((t) => (
        <button
          key={t.id}
          type="button"
          role="tab"
          aria-selected={t.id === tab}
          className={`tab gap-2 ${t.id === tab ? "tab-active" : ""}`}
          onClick={() => page.nav.selectTab(t.id)}
        >
          {t.label}
          <span className={COUNT}>{tabCount(system, t.id)}</span>
        </button>
      ))}
    </div>
  );
}

function TalkgroupsView({ page, ops, system }: DetailProps) {
  const { link } = page.sel;
  const p = page.panel.selected;
  const { openForm } = page.nav;
  return (
    <TalkgroupsTab
      key={`${system.id}-${link.group ?? ""}-${link.tag ?? ""}`}
      systemRowId={system.id}
      talkgroups={page.content.talkgroups}
      groups={page.shared.groups}
      tags={page.shared.tags}
      blocked={page.content.blocked}
      loading={page.content.loadingTalkgroups}
      busy={page.runner.busy}
      initialGroup={link.group}
      initialTag={link.tag}
      openId={p?.kind === "talkgroup" ? p.id : null}
      onOpen={(tg, el) => openForm({ kind: "talkgroup", id: tg.id }, el)}
      onAdd={() => openForm({ kind: "talkgroup-create" })}
      onBulk={ops.talkgroups.bulk}
      onBlockMany={ops.blocks.blockMany}
      onDeleteMany={ops.talkgroups.removeMany}
    />
  );
}

function UnitsView({ page, system }: DetailProps) {
  const p = page.panel.selected;
  const { openForm } = page.nav;
  return (
    <UnitsTab
      systemRowId={system.id}
      units={page.content.units}
      loading={page.content.loadingUnits}
      openId={p?.kind === "unit" ? p.id : null}
      onOpen={(u, el) => openForm({ kind: "unit", id: u.id }, el)}
      onAdd={() => openForm({ kind: "unit-create" })}
    />
  );
}

function BlockedView({ page, ops, system }: DetailProps) {
  return (
    <BlockedTab
      blocked={system.blocked}
      talkgroups={page.content.talkgroups}
      autoPopulate={system.autoPopulateTalkgroups === 1}
      busy={page.runner.busy}
      onBlock={ops.blocks.block}
      onUnblock={ops.blocks.unblock}
    />
  );
}
