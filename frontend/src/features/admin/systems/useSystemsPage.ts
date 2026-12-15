import { useCallback, useMemo, useState, useSyncExternalStore } from "react";
import { useSearchParams } from "react-router-dom";
import {
  type DetailsState,
  type ToastApi,
  useDetails,
  useGetConfigQuery,
  useListGroupsQuery,
  useListSystemsQuery,
  useListTagsQuery,
  useListTalkgroupsQuery,
  useListUnitsQuery,
  useOpenParam,
  useToast,
} from "@/features/admin/_shell";
import type { AdminSystem } from "@/types";
import { systemsInOrder, tabFrom, type Tab } from "./systems";
import {
  autoCreateOn,
  defaultSystemId,
  linkedSystemId,
  messageOf,
  numberParam,
  type LabelLink,
  type Panel,
} from "./systemsPage";

const desktopQuery = "(min-width: 768px)";

function subscribeDesktop(cb: () => void) {
  if (typeof window.matchMedia !== "function") return () => undefined;
  const mq = window.matchMedia(desktopQuery);
  mq.addEventListener("change", cb);
  return () => mq.removeEventListener("change", cb);
}

function isDesktop() {
  return typeof window.matchMedia !== "function" || window.matchMedia(desktopQuery).matches;
}

/** Whether the window is desktop-wide: list and detail side by side. */
function useIsDesktop(): boolean {
  return useSyncExternalStore(subscribeDesktop, isDesktop, () => true);
}

export type SetParams = (patch: Record<string, string | null>) => void;

/** Changes some of the address's parameters, replacing the history entry. */
function useSetParams(): [URLSearchParams, SetParams] {
  const [search, setSearch] = useSearchParams();
  const setParams = useCallback<SetParams>(
    (patch) => {
      const next = new URLSearchParams(search);
      for (const [k, v] of Object.entries(patch)) {
        if (v == null) next.delete(k);
        else next.set(k, v);
      }
      setSearch(next, { replace: true });
    },
    [search, setSearch],
  );
  return [search, setParams];
}

/** The system a group or tag link lands on, once its talkgroups have loaded. */
function useLinkedSystem({ group, tag }: LabelLink): number | null {
  const linking = group != null || tag != null;
  const { data } = useListTalkgroupsQuery(undefined, { skip: !linking });
  return useMemo(
    () => (linking ? linkedSystemId(data, { group, tag }) : null),
    [linking, data, group, tag],
  );
}

/**
 * The chosen system: the address's, else the one a group or tag link points
 * at, else on a desktop the first.
 */
function useSystemSelection(desktop: boolean) {
  const [search, setParams] = useSetParams();
  const { data, isLoading } = useListSystemsQuery();
  const systems = useMemo(() => systemsInOrder(data), [data]);
  const paramId = numberParam(search.get("system"));
  const link = { group: numberParam(search.get("group")), tag: numberParam(search.get("tag")) };
  const linkedSystem = useLinkedSystem(link);
  const selectedId = paramId ?? linkedSystem ?? defaultSystemId(desktop, systems);
  const system = systems.find((s) => s.id === selectedId) ?? null;
  const tab: Tab = tabFrom(search.get("tab"));
  const fromAddress = paramId != null || linkedSystem != null;
  return {
    systems,
    loadingSystems: isLoading,
    link,
    tab,
    selectedId,
    system,
    fromAddress,
    setParams,
  };
}

/** The chosen system's talkgroups and units. */
function useSystemContent(system: AdminSystem | null) {
  const tgs = useListTalkgroupsQuery(system?.id, { skip: !system });
  const us = useListUnitsQuery(system?.id, { skip: !system });
  const talkgroups = useMemo(
    () => (system ? (tgs.data ?? []).filter((t) => t.systemId === system.id) : []),
    [tgs.data, system],
  );
  const units = useMemo(
    () => (system ? (us.data ?? []).filter((u) => u.systemId === system.id) : []),
    [us.data, system],
  );
  const blocked = useMemo(() => new Set(system?.blocked ?? []), [system]);
  const talkgroupIds = useMemo(
    () => (tgs.data ? talkgroups.map((t) => t.id) : undefined),
    [tgs.data, talkgroups],
  );
  return {
    talkgroups,
    units,
    blocked,
    talkgroupIds,
    loadingTalkgroups: tgs.isLoading,
    loadingUnits: us.isLoading,
  };
}

export type Run = (work: () => Promise<void>, fallback: string) => Promise<boolean>;

/**
 * Runs one change at a time: busy while it runs, and on failure the
 * server's message in the open form and as a toast.
 */
function useRunner(toast: ToastApi) {
  const [busy, setBusy] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const run: Run = async (work, fallback) => {
    setBusy(true);
    setFormError(null);
    try {
      await work();
      return true;
    } catch (e) {
      const msg = messageOf(e, fallback);
      setFormError(msg);
      toast.error(msg);
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { busy, formError, setFormError, run };
}

/** The groups, tags and settings every tab and form shares. */
function useShared() {
  const { data: groups } = useListGroupsQuery();
  const { data: tags } = useListTagsQuery();
  const { data: config } = useGetConfigQuery();
  return {
    groups: groups ?? [],
    tags: tags ?? [],
    configLoaded: !!config,
    autoCreate: autoCreateOn(config?.settings),
  };
}

/** What every change needs: the chosen system and how to report and move on. */
export interface PageCtx {
  system: AdminSystem | null;
  run: Run;
  toast: ToastApi;
  panel: DetailsState<Panel>;
  setParams: SetParams;
}

export type Page = ReturnType<typeof useSystemsPage>;

/** The Systems & talkgroups page's state. */
export function useSystemsPage() {
  const desktop = useIsDesktop();
  const toast = useToast();
  const sel = useSystemSelection(desktop);
  const content = useSystemContent(sel.system);
  const runner = useRunner(toast);
  const panel = useDetails<Panel>();
  useOpenParam(content.talkgroupIds, (id) => panel.open({ kind: "talkgroup", id }));
  const ctx: PageCtx = {
    system: sel.system,
    run: runner.run,
    toast,
    panel,
    setParams: sel.setParams,
  };
  return {
    desktop,
    sel,
    content,
    runner,
    panel,
    shared: useShared(),
    ctx,
    nav: navigation(ctx, runner.setFormError),
  };
}

/** Moving between systems, tabs and forms; each clears the last form's error. */
function navigation(ctx: PageCtx, setFormError: (e: string | null) => void) {
  const { panel, setParams } = ctx;
  return {
    selectSystem: (id: number | null) => {
      panel.reset();
      setFormError(null);
      setParams({ system: id == null ? null : String(id), group: null, tag: null, tab: null });
    },
    selectTab: (next: Tab) => {
      panel.reset();
      setFormError(null);
      setParams({ tab: next === "talkgroups" ? null : next });
    },
    openForm: (next: Panel, opener?: HTMLElement) => {
      setFormError(null);
      panel.open(next, opener);
    },
  };
}
