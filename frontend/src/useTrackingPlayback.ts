import { useCallback, useEffect, useRef, useState } from "react";
import { actions, api, store, useAppDispatch } from "./store";
import type { Session } from "./types";

export function useTrackingPlayback(
  sessionId: string | undefined,
  enabled: boolean,
  paused: boolean,
) {
  const dispatch = useAppDispatch();
  const pending = useRef<Promise<void> | null>(null);
  const manualBusy = useRef(false);
  const [working, setWorking] = useState(false);
  const [offline, setOffline] = useState(false);
  const [error, setError] = useState("");

  const update = useCallback(
    (id: string, request: () => Promise<Session>) => {
      const work = request().then((snapshot) => {
        if (store.getState().session?.id === id) {
          dispatch(actions.setSession(snapshot));
          setOffline(false);
        }
      });
      pending.current = work;
      return work.finally(() => {
        if (pending.current === work) pending.current = null;
      });
    },
    [dispatch],
  );

  useEffect(() => {
    setOffline(false);
    setError("");
  }, [sessionId]);

  useEffect(() => {
    if (!enabled || !sessionId) return;
    const id = sessionId;
    let stopped = false;
    const tick = async () => {
      if (stopped || manualBusy.current || pending.current || document.hidden)
        return;
      const current = store.getState().session;
      if (current?.id !== id || !current.execution) return;
      const execution = current.execution;
      if (execution.state !== "active") return;
      const advance = !paused && execution.clock < 180;
      try {
        await update(id, () =>
          advance
            ? api<Session>(`/sessions/${id}/demo-events`, "POST", {
                kind: "advance",
                targetMinute: execution.clock + 1,
                restaurantId: "",
                commandId: crypto.randomUUID(),
              })
            : api<Session>(`/sessions/${id}/status`),
        );
      } catch {
        if (stopped || manualBusy.current || pending.current) return;
        // A second tab can advance the same absolute clock. Refresh rather than
        // guessing an order state or retrying an obsolete transition.
        try {
          await update(id, () => api<Session>(`/sessions/${id}/status`));
        } catch {
          if (!stopped && store.getState().session?.id === id) setOffline(true);
        }
      }
    };
    const timer = window.setInterval(() => void tick(), paused ? 2000 : 1000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [enabled, sessionId, paused, update]);

  const command = useCallback(
    async (kind: string, targetMinute = 0, restaurantId = "") => {
      if (!sessionId || manualBusy.current) return;
      manualBusy.current = true;
      setWorking(true);
      setError("");
      try {
        await pending.current?.catch(() => undefined);
        const current = store.getState().session;
        if (current?.id !== sessionId || !current.execution) return;
        const target =
          kind === "advance"
            ? Math.max(current.execution.clock, targetMinute)
            : targetMinute;
        await update(sessionId, () =>
          api<Session>(`/sessions/${sessionId}/demo-events`, "POST", {
            kind,
            targetMinute: target,
            restaurantId,
            commandId: crypto.randomUUID(),
          }),
        );
      } catch (err) {
        setError(
          err instanceof Error
            ? err.message
            : "Could not update the simulation.",
        );
      } finally {
        manualBusy.current = false;
        setWorking(false);
      }
    },
    [sessionId, update],
  );

  return { command, working, offline, error, clearError: () => setError("") };
}
