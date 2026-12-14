// Internal barrel for the admin chrome (slice, hooks, providers, and the
// primitives every admin page is built from). Sub-features under
// features/admin/<x>/ import from here. The leading underscore marks this as
// not-a-feature-itself; sibling sub-features may import _shell/. _shell/
// imports a sub-feature only through its barrel, and only where the chrome
// needs it (useAdminWebSocket feeds tr.* events to trunk-recorder).
export * from "./adminSlice";
export * from "./useAdminWebSocket";
export * from "./useAdminWsOps";
export * from "./useNavigationGuard";
export * from "./useWsQuery";
export * from "./useAdminWsStatus";
export * from "./useDetails";
export * from "./useOpenParam";
export * from "./useToast";
export * from "./DetailsPanel";
export * from "./InlineConfirm";
export * from "./ActionButton";
export * from "./OpenButton";
export * from "./DataTable";
export * from "./FilterChips";
export * from "./SearchBox";
export * from "./PageHeader";
export * from "./Card";
export * from "./StatTile";
export * from "./Notice";
export * from "./useHour12";
export * from "./Field";
export * from "./SystemPicker";
export * from "./nav";
export * from "./CommandPalette";
export * from "./format";
export { useNow } from "./useNow";
export { useElementWidth } from "./useElementWidth";
