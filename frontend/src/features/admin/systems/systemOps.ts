import { useState } from "react";
import {
  plural,
  useBlockTalkgroupMutation,
  useBulkTalkgroupsMutation,
  useCreateSystemMutation,
  useCreateTalkgroupMutation,
  useCreateUnitMutation,
  useDeleteSystemMutation,
  useDeleteTalkgroupMutation,
  useDeleteTalkgroupsMutation,
  useDeleteUnitMutation,
  useLazyExportTalkgroupsQuery,
  useLazyExportUnitsQuery,
  useReorderSystemsMutation,
  useUnblockTalkgroupMutation,
  useUpdateSystemMutation,
  useUpdateTalkgroupMutation,
  useUpdateUnitMutation,
} from "@/features/admin/_shell";
import type {
  AdminSystem,
  AdminSystemInput,
  AdminTalkgroup,
  AdminTalkgroupInput,
  AdminUnit,
  AdminUnitInput,
} from "@/types";
import { csvEntityFor, type CsvEntity } from "./systems";
import type { BulkChange } from "./TalkgroupsTab";
import { exportFileName, moveId, orderChanged, shownInOrder } from "./systemsPage";
import type { Page, PageCtx } from "./useSystemsPage";

/** The first element a mutation hook returns: the function that sends it. */
type Trigger<H extends (...args: never[]) => readonly unknown[]> = ReturnType<H>[0];

/** Adding, saving and deleting the chosen system. */
export function useSystemOps(ctx: PageCtx) {
  const [create] = useCreateSystemMutation();
  const [update] = useUpdateSystemMutation();
  const [remove] = useDeleteSystemMutation();
  return {
    create: createSystem(ctx, create),
    update: updateSystem(ctx, update),
    remove: removeSystem(ctx, remove),
  };
}

function createSystem(ctx: PageCtx, create: Trigger<typeof useCreateSystemMutation>) {
  return (values: AdminSystemInput) =>
    ctx.run(async () => {
      const created = await create(values).unwrap();
      ctx.toast.success(`Created ${values.label}.`);
      ctx.panel.close();
      ctx.setParams({ system: String(created.id), tab: null });
    }, "The system could not be created.");
}

function updateSystem(ctx: PageCtx, update: Trigger<typeof useUpdateSystemMutation>) {
  return async (values: AdminSystemInput) => {
    const { system } = ctx;
    if (!system) return false;
    return ctx.run(async () => {
      await update({ ...values, id: system.id }).unwrap();
      ctx.toast.success(`Saved ${values.label}.`);
      ctx.panel.close();
    }, "The system could not be saved.");
  };
}

function removeSystem(ctx: PageCtx, remove: Trigger<typeof useDeleteSystemMutation>) {
  return () => {
    const { system } = ctx;
    if (!system) return;
    void ctx.run(async () => {
      const r = await remove(system.id).unwrap();
      const what = `${plural(r.talkgroups, "talkgroup")} and ${plural(r.units, "unit")}`;
      ctx.toast.success(`Deleted ${system.label} with ${what}.`);
      ctx.panel.reset();
      ctx.setParams({ system: null, tab: null });
    }, "The system could not be deleted.");
  };
}

/** Arranging the systems' display order: moves are kept until Done saves them. */
export function useReorder(ctx: PageCtx, systems: AdminSystem[]) {
  const [reordering, setReordering] = useState(false);
  const [order, setOrder] = useState<number[] | null>(null);
  const [save] = useReorderSystemsMutation();
  const shown = shownInOrder(systems, order);
  const move = (id: number, dir: -1 | 1) => {
    const next = moveId(
      shown.map((s) => s.id),
      id,
      dir,
    );
    if (next) setOrder(next);
  };
  const finish = async () => {
    if (orderChanged(order, systems)) await saveOrder(ctx, save, order);
    setReordering(false);
    setOrder(null);
  };
  return { reordering, start: () => setReordering(true), shown, move, finish };
}

function saveOrder(ctx: PageCtx, save: Trigger<typeof useReorderSystemsMutation>, order: number[]) {
  return ctx.run(async () => {
    await save(order).unwrap();
    ctx.toast.success("Display order saved.");
  }, "The order could not be saved.");
}

/** Blocking and unblocking talkgroup numbers on the chosen system. */
export function useBlockOps(ctx: PageCtx) {
  const [block] = useBlockTalkgroupMutation();
  const [unblock] = useUnblockTalkgroupMutation();
  return {
    block: blockOne(ctx, block),
    unblock: unblockOne(ctx, unblock),
    blockMany: blockMany(ctx, block),
  };
}

function blockOne(ctx: PageCtx, block: Trigger<typeof useBlockTalkgroupMutation>) {
  return (talkgroupId: number) => {
    const { system } = ctx;
    if (!system) return Promise.resolve(false);
    return ctx.run(async () => {
      await block({ id: system.id, talkgroupId }).unwrap();
      ctx.toast.success(`Blocked ${talkgroupId}.`);
    }, "The talkgroup could not be blocked.");
  };
}

function unblockOne(ctx: PageCtx, unblock: Trigger<typeof useUnblockTalkgroupMutation>) {
  return (talkgroupId: number) => {
    const { system } = ctx;
    if (!system) return;
    void ctx.run(async () => {
      await unblock({ id: system.id, talkgroupId }).unwrap();
      ctx.toast.success(`Unblocked ${talkgroupId}.`);
    }, "The talkgroup could not be unblocked.");
  };
}

function blockMany(ctx: PageCtx, block: Trigger<typeof useBlockTalkgroupMutation>) {
  return async (talkgroupIds: number[]) => {
    const { system } = ctx;
    if (!system) return false;
    return ctx.run(async () => {
      for (const talkgroupId of talkgroupIds) await block({ id: system.id, talkgroupId }).unwrap();
      ctx.toast.success(`Blocked ${plural(talkgroupIds.length, "talkgroup")}.`);
    }, "The talkgroups could not be blocked.");
  };
}

/** Adding, saving and deleting talkgroups, one at a time or many. */
export function useTalkgroupOps(ctx: PageCtx) {
  const [create] = useCreateTalkgroupMutation();
  const [update] = useUpdateTalkgroupMutation();
  const [remove] = useDeleteTalkgroupMutation();
  const [removeMany] = useDeleteTalkgroupsMutation();
  const [bulk] = useBulkTalkgroupsMutation();
  return {
    add: addTalkgroup(ctx, create),
    save: saveTalkgroup(ctx, update),
    remove: removeTalkgroup(ctx, remove),
    removeMany: removeTalkgroups(ctx, removeMany),
    bulk: bulkChange(ctx, bulk),
  };
}

/** Adds a talkgroup; with again, the form stays open for the next one. */
function addTalkgroup(ctx: PageCtx, create: Trigger<typeof useCreateTalkgroupMutation>) {
  return (values: AdminTalkgroupInput, again: boolean) =>
    ctx.run(async () => {
      await create(values).unwrap();
      ctx.toast.success(`Added ${values.talkgroupId}${values.label ? ` ${values.label}` : ""}.`);
      if (!again) ctx.panel.close();
    }, "The talkgroup could not be added.");
}

function saveTalkgroup(ctx: PageCtx, update: Trigger<typeof useUpdateTalkgroupMutation>) {
  return (tg: AdminTalkgroup, values: AdminTalkgroupInput) =>
    void ctx.run(async () => {
      await update({ ...values, id: tg.id }).unwrap();
      ctx.toast.success(`Saved ${values.talkgroupId}.`);
    }, "The talkgroup could not be saved.");
}

function removeTalkgroup(ctx: PageCtx, remove: Trigger<typeof useDeleteTalkgroupMutation>) {
  return (tg: AdminTalkgroup) =>
    void ctx.run(async () => {
      await remove(tg.id).unwrap();
      ctx.toast.success(`Deleted ${tg.talkgroupId}.`);
      ctx.panel.close();
    }, "The talkgroup could not be deleted.");
}

function removeTalkgroups(ctx: PageCtx, remove: Trigger<typeof useDeleteTalkgroupsMutation>) {
  return (ids: number[]) =>
    ctx.run(async () => {
      const r = await remove(ids).unwrap();
      ctx.toast.success(`Deleted ${plural(r.deleted, "talkgroup")}.`);
    }, "The talkgroups could not be deleted.");
}

function bulkChange(ctx: PageCtx, bulk: Trigger<typeof useBulkTalkgroupsMutation>) {
  return (change: BulkChange) =>
    ctx.run(async () => {
      const r = await bulk(change).unwrap();
      ctx.toast.success(`Updated ${plural(r.updated, "talkgroup")}.`);
    }, "The talkgroups could not be updated.");
}

/** Adding, saving and deleting units. */
export function useUnitOps(ctx: PageCtx) {
  const [create] = useCreateUnitMutation();
  const [update] = useUpdateUnitMutation();
  const [remove] = useDeleteUnitMutation();
  const save = (unit: AdminUnit | null, values: AdminUnitInput) =>
    void ctx.run(async () => {
      if (unit) await update({ ...values, id: unit.id }).unwrap();
      else await create(values).unwrap();
      ctx.toast.success(`${unit ? "Saved" : "Added"} unit ${values.unitId}.`);
      ctx.panel.close();
    }, "The unit could not be saved.");
  return { save, remove: removeUnit(ctx, remove) };
}

function removeUnit(ctx: PageCtx, remove: Trigger<typeof useDeleteUnitMutation>) {
  return (unit: AdminUnit) =>
    void ctx.run(async () => {
      await remove(unit.id).unwrap();
      ctx.toast.success(`Deleted unit ${unit.unitId}.`);
      ctx.panel.close();
    }, "The unit could not be deleted.");
}

/** Downloads the chosen system's talkgroups or units as CSV. */
export function useExportCsv(ctx: PageCtx, entity: CsvEntity) {
  const [exportTalkgroups] = useLazyExportTalkgroupsQuery();
  const [exportUnits] = useLazyExportUnitsQuery();
  return () => {
    const { system } = ctx;
    if (!system) return;
    void ctx.run(async () => {
      const exportRows = entity === "units" ? exportUnits : exportTalkgroups;
      const csv = await exportRows({ systemId: system.id }).unwrap();
      download(exportFileName(system, entity), csv);
    }, "The export failed.");
  };
}

function download(name: string, text: string) {
  const blob = new Blob([text], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** Every change the page can make, made once per render. */
export function usePageOps({ ctx, sel }: Pick<Page, "ctx" | "sel">) {
  return {
    system: useSystemOps(ctx),
    reorder: useReorder(ctx, sel.systems),
    blocks: useBlockOps(ctx),
    talkgroups: useTalkgroupOps(ctx),
    units: useUnitOps(ctx),
    exportCsv: useExportCsv(ctx, csvEntityFor(sel.tab)),
  };
}

/** What the page's parts are drawn from. */
export interface ViewProps {
  page: Page;
  ops: ReturnType<typeof usePageOps>;
}
