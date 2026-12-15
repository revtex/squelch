import { useState, useEffect, useCallback, useRef } from "react";
import { adminWsClient } from "@/shared/services/ws/adminClient";

// ─── useWsQuery ─────────────────────────────────────────────────────────────

interface WsQueryResult<T> {
  data: T | undefined;
  isLoading: boolean;
  isError: boolean;
  error: Error | null;
  refetch: () => void;
}

/** A ref that always holds the latest value, updated after each render. */
function useLatest<V>(value: V) {
  const ref = useRef(value);
  useEffect(() => {
    ref.current = value;
  });
  return ref;
}

/** One event topic, or several that each make the data stale. */
export type InvalidateTopics = string | readonly string[];

/** Calls refetch on every event on the topics; with debounceMs, once per burst. */
function useTopicRefetch(
  refetch: () => void,
  topics: InvalidateTopics | undefined,
  debounceMs: number,
) {
  // Joined, so a list written inline doesn't resubscribe on every render.
  const joined = typeof topics === "string" ? topics : (topics ?? []).join(",");
  useEffect(() => {
    if (!joined) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const onEvent = () => {
      if (debounceMs <= 0) {
        refetch();
        return;
      }
      if (timer) clearTimeout(timer);
      timer = setTimeout(refetch, debounceMs);
    };
    const offs = joined.split(",").map((topic) => adminWsClient.on(topic, onEvent));
    return () => {
      offs.forEach((off) => off());
      if (timer) clearTimeout(timer);
    };
  }, [refetch, joined, debounceMs]);
}

/** Calls refetch every pollingInterval ms, when one is given. */
function usePolling(refetch: () => void, pollingInterval: number | undefined) {
  useEffect(() => {
    if (!pollingInterval || pollingInterval <= 0) return;
    // Coerce the delay to a bounded integer and wrap refetch in an inline
    // arrow so only a locally-constructed function reference flows into
    // setInterval. setInterval only `eval`s its first argument when given a
    // string; by passing a function literal and a number here we also silence
    // Snyk's taint-through-JSON.stringify false positive.
    const delayMs = Math.max(1, Math.floor(Number(pollingInterval)));
    const id = setInterval(() => {
      refetch();
    }, delayMs);
    return () => clearInterval(id);
  }, [refetch, pollingInterval]);
}

/**
 * Hook that fetches data via admin WebSocket.
 * Mirrors RTK Query's useQuery return shape.
 * Re-fetches on mount, when op/params change, on WS connect, and on topic events.
 * Optional pollingInterval (ms) enables periodic auto-refresh.
 * With `skip` nothing is fetched and data stays undefined until it turns off.
 * With `debounceMs`, a burst of topic events refetches once, that long after
 * the last one (for topics that fire on every call).
 *
 * isLoading is derived rather than set when op or params change: it is true
 * until a request for the current op and params settles, or while a refetch
 * is in flight. A response for op/params that have since changed is dropped.
 */
export function useWsQuery<T>(
  op: string,
  params?: Record<string, unknown>,
  invalidateTopic?: InvalidateTopics,
  pollingInterval?: number,
  options?: { skip?: boolean; debounceMs?: number },
): WsQueryResult<T> {
  const skip = options?.skip ?? false;
  const [data, setData] = useState<T | undefined>(undefined);
  const [isError, setIsError] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  const [settledKey, setSettledKey] = useState<string | null>(null);
  const [refetching, setRefetching] = useState(false);

  const key = `${op}|${JSON.stringify(params ?? null)}`;
  const paramsRef = useLatest(params);
  const keyRef = useLatest(key);

  // Sends the request. Sets no state before it answers, so effects can call it.
  const run = useCallback(() => {
    if (skip || !adminWsClient.isConnected()) return;
    const current = () => keyRef.current === key;
    adminWsClient
      .request<T>(op, paramsRef.current)
      .then((result) => {
        if (!current()) return;
        setData(result);
        setIsError(false);
        setError(null);
      })
      .catch((e: unknown) => {
        if (!current()) return;
        setIsError(true);
        setError(e instanceof Error ? e : new Error(String(e)));
      })
      .finally(() => {
        setRefetching(false);
        if (current()) setSettledKey(key);
      });
  }, [op, key, skip, paramsRef, keyRef]);

  // Refetches on an event or on request, showing it as loading meanwhile.
  const refetch = useCallback(() => {
    if (skip || !adminWsClient.isConnected()) return;
    setRefetching(true);
    run();
  }, [run, skip]);

  // Initial fetch + refetch on param/op change
  useEffect(run, [run]);
  // Re-fetch on WS connection
  useEffect(() => adminWsClient.on("__connected__", refetch), [refetch]);
  useTopicRefetch(refetch, invalidateTopic, options?.debounceMs ?? 0);
  usePolling(refetch, pollingInterval);

  const isLoading = !skip && (refetching || settledKey !== key);
  return { data, isLoading, isError, error, refetch };
}

// ─── useWsMutation ──────────────────────────────────────────────────────────

interface MutationResult<TResult> {
  unwrap: () => Promise<TResult>;
}

interface MutationState {
  isLoading: boolean;
  isError: boolean;
}

interface WsMutationOptions<TArg> {
  /** Transform the argument before sending as params. */
  transformArg?: (arg: TArg) => Record<string, unknown>;
  /** Custom timeout in ms (default: REQUEST_TIMEOUT from adminWsClient). */
  timeoutMs?: number;
}

/**
 * Hook that sends a mutation via admin WebSocket.
 * Mirrors RTK Query's useMutation return shape: [trigger, { isLoading }]
 */
export function useWsMutation<TResult = void, TArg = Record<string, unknown>>(
  op: string,
  options?: WsMutationOptions<TArg>,
): [(arg: TArg) => MutationResult<TResult>, MutationState] {
  const [isLoading, setIsLoading] = useState(false);
  const [isError, setIsError] = useState(false);
  const opRef = useRef(op);
  const optionsRef = useRef(options);
  useEffect(() => {
    opRef.current = op;
    optionsRef.current = options;
  });

  const trigger = useCallback((arg: TArg): MutationResult<TResult> => {
    const params = optionsRef.current?.transformArg
      ? optionsRef.current.transformArg(arg)
      : (arg as unknown as Record<string, unknown>);

    setIsLoading(true);
    setIsError(false);

    const promise = adminWsClient
      .request<TResult>(opRef.current, params, optionsRef.current?.timeoutMs)
      .then((result) => {
        setIsLoading(false);
        return result;
      })
      .catch((e: unknown) => {
        setIsLoading(false);
        setIsError(true);
        throw e;
      });

    return {
      unwrap: () => promise,
    };
  }, []);

  return [trigger, { isLoading, isError }];
}

// ─── useLazyWsQuery ─────────────────────────────────────────────────────────

interface LazyQueryState<T> {
  data: T | undefined;
  isFetching: boolean;
  isLoading: boolean;
}

interface LazyQueryResult<T> {
  data: T;
  unwrap: () => Promise<T>;
}

/**
 * Lazy query hook — doesn't fetch until trigger() is called.
 * Mirrors RTK Query's useLazyQuery return shape: [trigger, { data, isFetching }]
 */
export function useLazyWsQuery<TResult, TArg = void>(
  op: string,
  options?: { transformArg?: (arg: TArg) => Record<string, unknown> },
): [(arg: TArg) => LazyQueryResult<TResult>, LazyQueryState<TResult>] {
  const [data, setData] = useState<TResult | undefined>(undefined);
  const [isFetching, setIsFetching] = useState(false);
  const opRef = useRef(op);
  const optionsRef = useRef(options);
  useEffect(() => {
    opRef.current = op;
    optionsRef.current = options;
  });

  const trigger = useCallback((arg: TArg): LazyQueryResult<TResult> => {
    const params = optionsRef.current?.transformArg
      ? optionsRef.current.transformArg(arg)
      : (arg as unknown as Record<string, unknown> | undefined);

    setIsFetching(true);

    const promise = adminWsClient
      .request<TResult>(opRef.current, params ?? undefined)
      .then((result) => {
        setData(result);
        setIsFetching(false);
        return result;
      })
      .catch((e: unknown) => {
        setIsFetching(false);
        throw e;
      });

    return {
      data: undefined as unknown as TResult,
      unwrap: () => promise,
    };
  }, []);

  return [trigger, { data, isFetching, isLoading: isFetching }];
}
