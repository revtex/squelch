import { Link } from "react-router-dom";
import { Info, Plus } from "lucide-react";
import { Card, Notice, PageHeader } from "@/features/admin/_shell";
import SystemDetail from "./SystemDetail";
import SystemList from "./SystemList";
import SystemOverlays from "./SystemOverlays";
import { usePageOps, type ViewProps } from "./systemOps";
import { useSystemsPage } from "./useSystemsPage";

/** Systems on the left, the chosen one's talkgroups, units and blocked list on the right. */
export default function SystemsPanel() {
  const page = useSystemsPage();
  const ops = usePageOps(page);
  const addSystem = (e: React.MouseEvent<HTMLButtonElement>) =>
    page.nav.openForm({ kind: "system-create" }, e.currentTarget);
  return (
    <div className="flex flex-col gap-[18px]">
      <PageHeader
        title="Systems & talkgroups"
        subtitle="One system per radio network your recorders upload. Pick a system to work on its talkgroups and units."
        actions={
          <button type="button" className="btn btn-primary" onClick={addSystem}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            Add system
          </button>
        }
      />
      {page.shared.configLoaded && <AutoCreateNotice on={page.shared.autoCreate} />}
      <div className={page.desktop ? "grid grid-cols-[17.5rem_1fr] items-start gap-[18px]" : ""}>
        <SystemsMain page={page} ops={ops} />
      </div>
      <SystemOverlays page={page} ops={ops} />
    </div>
  );
}

/** Whether uploads for an unknown system number create one or are rejected. */
function AutoCreateNotice({ on }: { on: boolean }) {
  return (
    <Notice
      icon={<Info />}
      action={
        <Link to="/admin/settings?q=Create%20systems" className="btn btn-sm">
          Change
        </Link>
      }
    >
      <b className="font-semibold">Create systems from uploads</b>{" "}
      {on
        ? "is on. Unknown system numbers become new systems with talkgroup auto-create on."
        : "is off. Uploads for an unknown system number are rejected."}
    </Notice>
  );
}

/**
 * On a desktop the list and the chosen system side by side; on a phone the
 * list, or the system the address names.
 */
function SystemsMain({ page, ops }: ViewProps) {
  const { desktop } = page;
  const { system, fromAddress } = page.sel;
  const showDetail = !!system && (desktop || fromAddress);
  return (
    <>
      {(desktop || !system) && <SystemsCard page={page} ops={ops} />}
      {showDetail && system && <SystemDetail page={page} ops={ops} system={system} />}
      {desktop && !system && <ChooseHint page={page} ops={ops} />}
    </>
  );
}

/** On a desktop with systems loaded but none chosen. */
function ChooseHint({ page }: ViewProps) {
  const { systems, loadingSystems } = page.sel;
  if (loadingSystems || systems.length === 0) return null;
  return <p className="p-4 text-sm text-base-content-dim">Choose a system.</p>;
}

function SystemsCard({ page, ops }: ViewProps) {
  const { reorder } = ops;
  const { systems, selectedId, loadingSystems } = page.sel;
  return (
    <Card
      title="Systems"
      count={systems.length}
      bodyClassName=""
      meta={systems.length > 1 && <ReorderButton page={page} ops={ops} />}
    >
      {loadingSystems ? (
        <p className="p-4 text-sm text-base-content-dim">Loading…</p>
      ) : (
        <SystemList
          systems={reorder.shown}
          selectedId={selectedId}
          onSelect={page.nav.selectSystem}
          reordering={reorder.reordering}
          onMove={reorder.move}
        />
      )}
    </Card>
  );
}

/** Reorder starts arranging the list; Done saves the new order. */
function ReorderButton({ page, ops }: ViewProps) {
  const { reorder } = ops;
  if (!reorder.reordering) {
    return (
      <button type="button" className="btn btn-ghost btn-xs" onClick={reorder.start}>
        Reorder
      </button>
    );
  }
  return (
    <button
      type="button"
      className="btn btn-primary btn-xs"
      disabled={page.runner.busy}
      onClick={() => void reorder.finish()}
    >
      Done
    </button>
  );
}
