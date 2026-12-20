import { useEffect, useRef } from "react";
import {
  ArrowRight,
  Clock3,
  Code2,
  Database,
  Pause,
  Play,
  Radio,
  Repeat2,
  X,
  XCircle,
} from "lucide-react";
import type { Integration, Session } from "./types";

type Props = {
  open: boolean;
  onClose: () => void;
  integration: Integration | null;
  session: Session | null;
  paused: boolean;
  onPause: (paused: boolean) => void;
  busy: boolean;
  error: string;
  onCommand: (
    kind: string,
    targetMinute?: number,
    restaurantId?: string,
  ) => Promise<void>;
  onReset: () => void;
};

const pct = (value: number) => `${Math.round(value * 100)}%`;

export default function DemoTools({
  open,
  onClose,
  integration,
  session,
  paused,
  onPause,
  busy,
  error,
  onCommand,
  onReset,
}: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const execution = session?.execution;
  const plan = session?.plan;
  const events = session?.events ?? [];
  const active = execution?.state === "active";
  const canAdvance = active && execution.clock < 180;

  useEffect(() => {
    if (open && !dialog.current?.open) dialog.current?.showModal();
    else if (!open && dialog.current?.open) dialog.current.close();
  }, [open]);

  return (
    <dialog
      ref={dialog}
      className="demo-tools-drawer"
      aria-labelledby="demo-tools-title"
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      {open && (
        <div className="demo-tools-content">
          <header className="demo-tools-header">
            <div>
              <span className="eyebrow">
                <Code2 size={15} /> PRESENTER VIEW
              </span>
              <h2 id="demo-tools-title">Demo Tools</h2>
              <p className="muted small">
                Technical evidence and simulation controls.
              </p>
            </div>
            <button
              className="icon-button"
              aria-label="Close Demo Tools"
              onClick={onClose}
            >
              <X size={23} />
            </button>
          </header>
          {error && (
            <p className="demo-tool-error" role="alert">
              {error}
            </p>
          )}
          {execution && (
            <section
              className="demo-tool-section"
              aria-labelledby="playback-title"
            >
              <div className="section-flex">
                <h3 id="playback-title">Order simulation</h3>
                <span className="badge outline">
                  {active ? (paused ? "Paused" : "Playing") : execution.state === "partial" ? "Closed" : "Complete"}
                </span>
              </div>
              <div className="demo-clock">
                <Clock3 size={24} />
                <div>
                  <small>Virtual elapsed time</small>
                  <strong>+{execution.clock} min</strong>
                </div>
                <button
                  className="outline-button"
                  disabled={!canAdvance || busy}
                  onClick={() => onPause(!paused)}
                >
                  {paused ? <Play size={15} /> : <Pause size={15} />}
                  {paused ? "Play" : "Pause"}
                </button>
              </div>
              <p className="muted small">
                Playback advances one simulated minute per second while the page is visible. Opening this panel pauses playback. Closing it resumes the customer experience.
              </p>
              <div className="clock-actions">
                <button
                  className="outline-button"
                  disabled={!canAdvance || busy}
                  onClick={() =>
                    void onCommand(
                      "advance",
                      Math.min(180, execution.clock + 5),
                    )
                  }
                >
                  +5 min
                </button>
                <button
                  className="outline-button"
                  disabled={!canAdvance || busy}
                  onClick={() =>
                    void onCommand(
                      "advance",
                      Math.min(180, execution.clock + 15),
                    )
                  }
                >
                  +15 min
                </button>
              </div>
              <button
                className="primary wide"
                disabled={!canAdvance || busy}
                onClick={() =>
                  void onCommand(
                    "advance",
                    Math.min(
                      180,
                      Math.max(
                        execution.clock + 1,
                        ...execution.legs
                          .filter((leg) => leg.state !== "cancelled")
                          .map((leg) => Math.ceil(leg.eta)),
                      ),
                    ),
                  )
                }
              >
                Advance to arrival <ArrowRight size={17} />
              </button>
              {active && (
                <>
                  <h4 className="demo-subheading">Simulate a disruption</h4>
                  {execution.legs
                    .filter(
                      (leg) =>
                        leg.state !== "delivered" && leg.state !== "cancelled",
                    )
                    .map((leg) => (
                      <div className="disruption" key={leg.restaurantId}>
                        <span>{leg.name}</span>
                        <div>
                          <button
                            className="small-action"
                            disabled={busy}
                            onClick={() =>
                              void onCommand("delay", 0, leg.restaurantId)
                            }
                          >
                            <Clock3 size={14} /> +20m delay
                          </button>
                          <button
                            className="small-action danger"
                            disabled={busy}
                            onClick={() =>
                              void onCommand("cancel", 0, leg.restaurantId)
                            }
                          >
                            <XCircle size={14} /> Cancel
                          </button>
                        </div>
                      </div>
                    ))}
                </>
              )}
            </section>
          )}
          <section className="demo-tool-section">
            <div className="section-flex">
              <h3>Swiggy MCP integration</h3>
              <span className={`badge ${integration ? "good" : "outline"}`}>
                {integration ? "MCP connected" : "Connection pending"}
              </span>
            </div>
            <div className="demo-info-row">
              <Radio size={18} />
              <div>
                <strong>
                  {integration?.protocol ?? "Waiting for SDK connection"}
                </strong>
                <small>Official Go MCP SDK · local fixture server</small>
              </div>
            </div>
            <div className="demo-info-row">
              <Code2 size={18} />
              <div>
                <strong>{integration?.calls ?? 0} tool calls</strong>
                <small>
                  {integration?.tools.join(" · ") || "Read-only food tools"}
                </small>
              </div>
            </div>
            <p className="muted small">
              The catalog is a local fixture. Live Swiggy data and fulfillment
              require approved access.
            </p>
          </section>
          {plan && (
            <section className="demo-tool-section">
              <h3>Timing engine</h3>
              <p className="muted small">
                {plan.source} · {plan.samples.toLocaleString()} Monte Carlo
                samples · seed {plan.seed}
              </p>
              <div className="metric-row">
                <span>Regular arrival confidence</span>
                <strong>{pct(plan.baseline.probability)}</strong>
              </div>
              <div className="metric-row">
                <span>
                  {plan.candidate
                    ? "Coordinated arrival confidence"
                    : "Best feasible confidence"}
                </span>
                <strong>
                  {plan.candidate || plan.bestAttempt
                    ? pct((plan.candidate ?? plan.bestAttempt)!.probability)
                    : "—"}
                </strong>
              </div>
              <div className="metric-row">
                <span>90th-percentile arrival gap</span>
                <strong>
                  {Math.round(plan.baseline.p90Gap)}m
                  {plan.candidate
                    ? ` → ${Math.round(plan.candidate.p90Gap)}m`
                    : ""}
                </strong>
              </div>
              <p className="muted small">
                {plan.reason} The recommendation requires a 75% confidence
                threshold and must respect the selected wait limit.
              </p>
            </section>
          )}
          {execution && (
            <section className="demo-tool-section">
              <div className="section-flex">
                <h3>Event journal</h3>
                <span className="badge outline">{events.length} events</span>
              </div>
              <div className="event-list">
                {[...events].reverse().map((event) => (
                  <div className="event" key={event.id}>
                    <div className="event-marker">
                      <span />
                    </div>
                    <div>
                      <strong>{event.message}</strong>
                      <small>
                        {event.type} · Event #{event.sequence}
                      </small>
                    </div>
                    <span>+{event.minute}m</span>
                  </div>
                ))}
              </div>
            </section>
          )}
          <section className="demo-tool-section demo-persistence">
            <Database size={19} />
            <div>
              <h3>Reliable state</h3>
              <p className="muted small">
                Order transitions and their events are stored in SQLite and
                restored on refresh. Confirmation and release commands are
                idempotent.
              </p>
            </div>
          </section>
          {execution && (
            <button
              className="outline-button demo-reset"
              disabled={busy}
              onClick={onReset}
            >
              <Repeat2 size={16} /> Reset to a new meal
            </button>
          )}
        </div>
      )}
    </dialog>
  );
}
