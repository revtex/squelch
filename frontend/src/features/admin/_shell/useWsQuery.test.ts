import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useWsQuery } from "@/features/admin/_shell/useWsQuery";

// Each request waits until the test answers it, so loading can be watched.
interface Pending {
  params: unknown;
  resolve: (value: unknown) => void;
  reject: (e: unknown) => void;
}
const pending: Pending[] = [];
const listeners = new Map<string, (() => void)[]>();
let connected = true;

vi.mock("@/shared/services/ws/adminClient", () => ({
  adminWsClient: {
    isConnected: () => connected,
    request: (_op: string, params: unknown) =>
      new Promise((resolve, reject) => {
        pending.push({ params, resolve, reject });
      }),
    on: (topic: string, cb: () => void) => {
      listeners.set(topic, [...(listeners.get(topic) ?? []), cb]);
      return () =>
        listeners.set(
          topic,
          (listeners.get(topic) ?? []).filter((l) => l !== cb),
        );
    },
  },
}));

function emit(topic: string) {
  for (const cb of listeners.get(topic) ?? []) cb();
}

async function answer(index: number, value: unknown) {
  await act(async () => {
    pending[index].resolve(value);
    await Promise.resolve();
  });
}

beforeEach(() => {
  pending.length = 0;
  listeners.clear();
  connected = true;
});

describe("useWsQuery", () => {
  it("is loading until the first answer, then holds the data", async () => {
    const { result } = renderHook(() => useWsQuery<string>("op", { a: 1 }));
    expect(result.current.isLoading).toBe(true);
    expect(pending).toHaveLength(1);

    await answer(0, "first");
    expect(result.current.isLoading).toBe(false);
    expect(result.current.data).toBe("first");
  });

  it("loads again when params change, and drops an answer for the old params", async () => {
    const { result, rerender } = renderHook(({ a }) => useWsQuery<string>("op", { a }), {
      initialProps: { a: 1 },
    });
    rerender({ a: 2 });
    expect(pending.map((p) => p.params)).toEqual([{ a: 1 }, { a: 2 }]);
    expect(result.current.isLoading).toBe(true);

    await answer(1, "for 2");
    expect(result.current.data).toBe("for 2");
    expect(result.current.isLoading).toBe(false);

    // The slower answer for the old params arrives last and is ignored.
    await answer(0, "for 1");
    expect(result.current.data).toBe("for 2");
    expect(result.current.isLoading).toBe(false);
  });

  it("shows a topic-driven refetch as loading until it answers", async () => {
    const { result } = renderHook(() => useWsQuery<string>("op", undefined, "things.changed"));
    await answer(0, "v1");

    act(() => emit("things.changed"));
    expect(result.current.isLoading).toBe(true);
    await answer(1, "v2");
    expect(result.current.isLoading).toBe(false);
    expect(result.current.data).toBe("v2");
  });

  it("refetches on any of several topics, and stops listening once unmounted", async () => {
    const { result, unmount } = renderHook(() =>
      useWsQuery<string>("op", undefined, ["a.updated", "b.updated"]),
    );
    await answer(0, "v1");

    act(() => emit("b.updated"));
    await answer(1, "v2");
    expect(result.current.data).toBe("v2");

    act(() => emit("a.updated"));
    await answer(2, "v3");
    expect(result.current.data).toBe("v3");
    expect(pending).toHaveLength(3);

    unmount();
    emit("a.updated");
    emit("b.updated");
    expect(pending).toHaveLength(3);
  });

  it("with skip, sends nothing and is not loading", () => {
    const { result } = renderHook(() =>
      useWsQuery<string>("op", undefined, undefined, undefined, { skip: true }),
    );
    expect(pending).toHaveLength(0);
    expect(result.current.isLoading).toBe(false);
  });

  it("waits for the connection, then fetches", async () => {
    connected = false;
    const { result } = renderHook(() => useWsQuery<string>("op"));
    expect(pending).toHaveLength(0);
    expect(result.current.isLoading).toBe(true);

    connected = true;
    act(() => emit("__connected__"));
    await waitFor(() => expect(pending).toHaveLength(1));
    await answer(0, "online");
    expect(result.current.data).toBe("online");
    expect(result.current.isLoading).toBe(false);
  });

  it("reports a failed request as an error", async () => {
    const { result } = renderHook(() => useWsQuery<string>("op"));
    await act(async () => {
      pending[0].reject(new Error("nope"));
      await Promise.resolve();
    });
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error?.message).toBe("nope");
    expect(result.current.isLoading).toBe(false);
  });
});
