import { useEffect, useRef, useState, type CSSProperties } from "react";
import {
  ArrowLeft,
  ArrowRight,
  Check,
  ChevronDown,
  Clock3,
  Code2,
  MapPin,
  Minus,
  Plus,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  TimerReset,
  XCircle,
  Zap,
  AlertTriangle,
  CircleDot,
  RefreshCw,
  Compass,
  ReceiptText,
} from "lucide-react";
import { actions, api, useAppDispatch, useAppSelector } from "./store";
import Discovery, { FoodPhoto } from "./Discovery";
import DemoTools from "./DemoTools";
import Tracking from "./Tracking";
import { useTrackingPlayback } from "./useTrackingPlayback";
import type { Integration, Menu, Metrics, Restaurant, Session } from "./types";

const rupees = (n: number) =>
  `₹${(n / 100).toLocaleString("en-IN", { maximumFractionDigits: 2 })}`;
const pct = (n: number) => `${Math.round(n * 100)}%`;
const min = (n: number) => `${Math.round(n)} min`;
const errorText = (err: unknown) =>
  err instanceof Error
    ? err.message
    : "Something went wrong. Please try again.";

function Logo() {
  return (
    <div className="brand">
      <img className="logo-mark" src="/images/brand-mark.svg" alt="" />
      <span>
        Eat<span className="brand-accent">Together</span>
      </span>
    </div>
  );
}

function ArrivalSlider({
  id,
  label,
  min,
  max,
  value,
  onChange,
}: {
  id: string;
  label: string;
  min: number;
  max: number;
  value: number;
  onChange: (value: number) => void;
}) {
  const progress = ((value - min) / (max - min)) * 100;
  return (
    <div className="slider-field">
      <label htmlFor={id}>
        {label} <strong className="slider-value">{value} min</strong>
      </label>
      <input
        className="arrival-slider"
        id={id}
        type="range"
        min={min}
        max={max}
        step={1}
        value={value}
        aria-valuetext={`${value} minutes`}
        style={{ "--range-progress": `${progress}%` } as CSSProperties}
        onChange={(e) => onChange(Number(e.target.value))}
      />
      <div className="range-labels" aria-hidden="true">
        <span>{min} min</span>
        <span>{max} min</span>
      </div>
    </div>
  );
}

export default function App() {
  const dispatch = useAppDispatch();
  const {
    session,
    restaurants,
    menus,
    selected,
    choices,
    limits,
    integration,
  } = useAppSelector((s) => s);
  const [phase, setPhase] = useState<"select" | "compare" | "tracking">(
    "select",
  );
  const [mode, setMode] = useState<"regular" | "sync">("sync");
  const [consent, setConsent] = useState(false);
  const [loading, setLoading] = useState(true);
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [demoOpen, setDemoOpen] = useState(false);
  const [playbackPaused, setPlaybackPaused] = useState(false);
  const [vegetarian, setVegetarian] = useState(false);
  const requestKey = useRef("");
  const playback = useTrackingPlayback(
    session?.id,
    phase === "tracking" && !loading,
    playbackPaused,
  );

  async function refreshIntegration() {
    try {
      dispatch(actions.setIntegration(await api<Integration>("/integration")));
    } catch {
      /* optional status */
    }
  }

  async function loadMenu(id: string) {
    const { menu } = await api<{ menu: Menu }>(`/restaurants/${id}/menu`);
    dispatch(actions.setMenu(menu));
    return menu;
  }

  async function initialize(reset = false) {
    setLoading(true);
    setError("");
    setConsent(false);
    requestKey.current = "";
    setPlaybackPaused(false);
    try {
      const { restaurants: list } = await api<{ restaurants: Restaurant[] }>(
        "/restaurants",
      );
      dispatch(actions.setRestaurants(list));
      let current: Session | undefined;
      const saved = !reset && localStorage.getItem("eat-together-session");
      if (saved) {
        try {
          current = await api<Session>(`/sessions/${saved}/status`);
        } catch {
          /* expired session */
        }
      }
      if (!current) current = await api<Session>("/sessions", "POST");
      localStorage.setItem("eat-together-session", current.id);
      dispatch(actions.hydrateSession(current));
      if (!current.execution && current.limits.budgetPaise > 0) {
        dispatch(actions.setLimits({ ...current.limits, budgetPaise: 0 }));
      }
      const active = current.baskets.length
        ? current.baskets.map((b) => b.restaurant.id)
        : list.slice(0, 2).map((r) => r.id);
      dispatch(actions.setSelected(active));
      const loaded = await Promise.all(active.map(loadMenu));
      await Promise.allSettled(
        list
          .filter((restaurant) => !active.includes(restaurant.id))
          .map((restaurant) => loadMenu(restaurant.id)),
      );
      if (!current.baskets.length)
        loaded.forEach((menu) => {
          const item = menu.categories[0]?.items[0];
          if (item)
            dispatch(
              actions.setQuantity({
                restaurantId: menu.restaurant.id,
                itemId: item.id,
                quantity: 2,
              }),
            );
        });
      setPhase(
        current.execution
          ? "tracking"
          : current.plan && new Date(current.plan.expiresAt) > new Date()
            ? "compare"
            : "select",
      );
      setMode(current.plan?.candidate ? "sync" : "regular");
      await refreshIntegration();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void initialize();
  }, []);

  async function changeRestaurant(index: number, id: string) {
    if (selected.includes(id) || working) return;
    setWorking(true);
    setError("");
    try {
      const menu = menus[id] || (await loadMenu(id));
      const next = [...selected];
      next[index] = id;
      dispatch(actions.setSelected(next));
      const first = menu.categories[0]?.items[0];
      if (first && !choices[id])
        dispatch(
          actions.setQuantity({
            restaurantId: id,
            itemId: first.id,
            quantity: 1,
          }),
        );
      await refreshIntegration();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setWorking(false);
    }
  }

  const selectedItems = selected.map((id) => ({
    id,
    menu: menus[id],
    items: (menus[id]?.categories.flatMap((c) => c.items) || [])
      .map((item) => ({ item, quantity: choices[id]?.[item.id] || 0 }))
      .filter((i) => i.quantity > 0),
  }));
  const subtotal = selectedItems.reduce(
    (sum, b) =>
      sum + b.items.reduce((n, i) => n + i.quantity * i.item.pricePaise, 0),
    0,
  );
  const valid =
    selectedItems.length === 2 &&
    selectedItems.every((b) => b.items.length > 0);
  const selectedCount = selectedItems.reduce(
    (total, basket) =>
      total + basket.items.reduce((sum, item) => sum + item.quantity, 0),
    0,
  );
  const nonVegSelected = selectedItems.some((basket) =>
    basket.items.some(({ item }) => !item.veg),
  );

  function goExplore() {
    if (phase === "tracking") {
      if (session?.execution?.state !== "active") void initialize(true);
      return;
    }
    setPhase("select");
    requestAnimationFrame(() =>
      document
        .getElementById("discover")
        ?.scrollIntoView({ behavior: "smooth" }),
    );
  }

  function goMeal() {
    requestAnimationFrame(() =>
      document
        .getElementById("meal-summary")
        ?.scrollIntoView({ behavior: "smooth", block: "start" }),
    );
  }

  async function calculate() {
    if (!session || !valid) return;
    setWorking(true);
    setError("");
    setConsent(false);
    requestKey.current = "";
    try {
      const updated = await api<Session>(
        `/sessions/${session.id}/baskets`,
        "PUT",
        {
          version: session.version,
          limits,
          baskets: selectedItems.map((b) => ({
            restaurantId: b.id,
            items: b.items.map((i) => ({
              itemId: i.item.id,
              quantity: i.quantity,
            })),
          })),
        },
      );
      dispatch(actions.setSession(updated));
      const result = await api<Session>(
        `/sessions/${session.id}/plans`,
        "POST",
        { version: updated.version },
      );
      dispatch(actions.setSession(result));
      setMode(result.plan?.candidate ? "sync" : "regular");
      setPhase("compare");
      await refreshIntegration();
      window.scrollTo({ top: 0, behavior: "auto" });
    } catch (err) {
      setError(errorText(err));
    } finally {
      setWorking(false);
    }
  }

  async function confirm() {
    if (!session?.plan) return;
    setWorking(true);
    setError("");
    if (!requestKey.current) requestKey.current = crypto.randomUUID();
    try {
      const result = await api<Session>(
        `/sessions/${session.id}/confirm`,
        "POST",
        {
          planId: session.plan.id,
          version: session.plan.version,
          mode,
          consent,
          idempotencyKey: requestKey.current,
        },
      );
      dispatch(actions.setSession(result));
      setPhase("tracking");
      window.scrollTo({ top: 0, behavior: "auto" });
    } catch (err) {
      setError(errorText(err));
    } finally {
      setWorking(false);
    }
  }

  function openDemo() {
    playback.clearError();
    setPlaybackPaused(true);
    setDemoOpen(true);
    void refreshIntegration();
  }

  function closeDemo() {
    setDemoOpen(false);
    setPlaybackPaused(false);
  }

  const plan = session?.plan,
    execution = session?.execution;
  const timelineMax =
    Math.ceil(
      Math.max(
        60,
        ...(plan?.baseline.legs ?? []).map((l) => l.p90),
        ...(plan?.candidate?.legs ?? []).map((l) => l.p90),
      ) / 20,
    ) * 20;
  return (
    <div className="app">
      <header className="header">
        <div className="header-inner">
          <button
            className="brand-button"
            onClick={() => window.scrollTo({ top: 0, behavior: "smooth" })}
            aria-label="Eat Together home"
          >
            <Logo />
          </button>
          <div className="location">
            <MapPin size={20} />
            <span>
              <strong>Campus common room</strong>
              <small>Shared delivery location · Demo</small>
            </span>
          </div>
          <div className="header-right">
            <nav className="desktop-nav" aria-label="Main navigation">
              <button
                className={phase === "select" ? "nav-active" : ""}
                onClick={goExplore}
                disabled={loading || working || execution?.state === "active"}
              >
                <Compass size={19} />
                {phase === "tracking" ? "New meal" : "Explore"}
              </button>
              <button
                className={phase !== "select" ? "nav-active" : ""}
                onClick={goMeal}
              >
                {phase === "tracking" ? (
                  <ReceiptText size={19} />
                ) : (
                  <ShoppingBag size={19} />
                )}
                {phase === "tracking" ? "Orders" : "Meal"}{" "}
                {phase !== "tracking" && (
                  <span className="nav-count">{selectedCount}</span>
                )}
              </button>
            </nav>
          </div>
        </div>
      </header>
      <main className="container">
        <div className="breadcrumb">
          <span>Meal checkout</span>
          <span>/</span>
          <span>
            {phase === "select"
              ? "Build your meal"
              : phase === "compare"
                ? "Delivery timing"
                : "Order tracking"}
          </span>
        </div>
        <div className="progress-bar" aria-label="Checkout progress">
          {["Build meal", "Choose timing", "Track orders"].map((label, i) => (
            <div
              key={label}
              className={`step ${i === ["select", "compare", "tracking"].indexOf(phase) ? "active" : i < ["select", "compare", "tracking"].indexOf(phase) ? "done" : ""}`}
            >
              <span className="step-number">
                {i < ["select", "compare", "tracking"].indexOf(phase) ? (
                  <Check size={14} />
                ) : (
                  i + 1
                )}
              </span>
              <span>{label}</span>
              {i !== 2 && <span className="step-line" />}
            </div>
          ))}
        </div>
        {error && (
          <div className="error" role="alert">
            <AlertTriangle size={18} />
            <span>{error}</span>
            <button onClick={() => setError("")} aria-label="Dismiss error">
              <XCircle size={18} />
            </button>
          </div>
        )}
        {loading ? (
          <div className="loading">
            <RefreshCw className="spin" />
            <h2>Finding restaurants</h2>
            <p>Loading your meal and available menus.</p>
          </div>
        ) : !session ? (
          <div className="empty">
            <h2>Unable to start checkout</h2>
            <button className="primary" onClick={() => initialize()}>
              Try again
            </button>
          </div>
        ) : phase === "select" ? (
          <>
            <section className="meal-hero">
              <div className="meal-hero-copy">
                <div className="hero-kicker">
                  <span className="kicker-dot" /> EAT TOGETHER
                </div>
                <h1>
                  Different cravings.
                  <br />
                  <em>One mealtime.</em>
                </h1>
                <p>
                  Choose two restaurants and get your orders closer together, at
                  a time that works for everyone.
                </p>
                <button
                  className="primary hero-button"
                  onClick={() =>
                    document
                      .getElementById("discover")
                      ?.scrollIntoView({ behavior: "smooth" })
                  }
                >
                  Explore food <ArrowRight size={18} />
                </button>
              </div>
              <FoodPhoto
                imageKey="feast"
                label="Pizza, biryani and noodles shared at a table"
                className="hero-photo"
              />
            </section>
            <div className="layout">
              <div className="stack">
                <Discovery
                  restaurants={restaurants}
                  menus={menus}
                  selected={selected}
                  busy={working}
                  vegetarian={vegetarian}
                  onVegetarian={setVegetarian}
                  onReplace={changeRestaurant}
                />
                <div className="section-flex">
                  <div>
                    <h2>Build your meal</h2>
                    <p className="muted small">
                      Mix dishes from both kitchens.
                    </p>
                  </div>
                  <span className="badge outline">
                    {selected.length} restaurants
                  </span>
                </div>
                {vegetarian && nonVegSelected && (
                  <div className="diet-notice">
                    <span>
                      Your meal still contains selected non-vegetarian dishes.
                    </span>
                    <button
                      className="text-button"
                      onClick={() =>
                        selectedItems.forEach((basket) =>
                          basket.items
                            .filter(({ item }) => !item.veg)
                            .forEach(({ item }) =>
                              dispatch(
                                actions.setQuantity({
                                  restaurantId: basket.id,
                                  itemId: item.id,
                                  quantity: 0,
                                }),
                              ),
                            ),
                        )
                      }
                    >
                      Remove non-veg items
                    </button>
                  </div>
                )}
                {selected.map((id, index) => {
                  const r = restaurants.find((r) => r.id === id);
                  const menu = menus[id];
                  if (!r) return null;
                  return (
                    <section
                      className="restaurant-card"
                      key={id}
                      id={`menu-${id}`}
                    >
                      <div className="restaurant-head">
                        <FoodPhoto
                          imageKey={r.imageKey}
                          label={`${r.name} signature food`}
                          className="menu-photo"
                        />
                        <div className="restaurant-name">
                          <h3>{r.name}</h3>
                          <p>
                            {r.cuisines.join(" · ")} <span>·</span>{" "}
                            {r.distanceKm} km
                          </p>
                          <span className="eta">
                            <Clock3 size={14} /> {r.deliveryTimeRange}
                          </span>
                        </div>
                        <div className="select-wrap">
                          <select
                            aria-label={`Change restaurant ${index + 1}`}
                            value={id}
                            disabled={working}
                            onChange={(e) =>
                              changeRestaurant(index, e.target.value)
                            }
                          >
                            {restaurants.map((other) => (
                              <option
                                key={other.id}
                                value={other.id}
                                disabled={
                                  selected.includes(other.id) && other.id !== id
                                }
                              >
                                {other.name}
                              </option>
                            ))}
                          </select>
                          <ChevronDown size={14} />
                        </div>
                      </div>
                      {menu?.categories.map((category) => (
                        <div key={category.name} className="menu-category">
                          {category.items
                            .filter(
                              (item) =>
                                !vegetarian ||
                                item.veg ||
                                Boolean(choices[id]?.[item.id]),
                            )
                            .map((item) => {
                              let n = choices[id]?.[item.id] || 0;
                              return (
                                <div className="menu-row" key={item.id}>
                                  <div className="item-info">
                                    <span
                                      className={`food-dot ${item.veg ? "veg" : "nonveg"}`}
                                      title={
                                        item.veg
                                          ? "Vegetarian"
                                          : "Non-vegetarian"
                                      }
                                    />
                                    <div>
                                      <strong>{item.name}</strong>
                                      <small>{item.description}</small>
                                    </div>
                                  </div>
                                  <span className="item-price">
                                    {rupees(item.pricePaise)}
                                  </span>
                                  <div className="quantity">
                                    <button
                                      aria-label={`Remove ${item.name}`}
                                      disabled={n === 0}
                                      onClick={() =>
                                        dispatch(
                                          actions.setQuantity({
                                            restaurantId: id,
                                            itemId: item.id,
                                            quantity: n - 1,
                                          }),
                                        )
                                      }
                                    >
                                      <Minus size={15} />
                                    </button>
                                    <b>{n}</b>
                                    <button
                                      aria-label={`Add ${item.name}`}
                                      disabled={n >= 10 || !item.inStock}
                                      onClick={() =>
                                        dispatch(
                                          actions.setQuantity({
                                            restaurantId: id,
                                            itemId: item.id,
                                            quantity: n + 1,
                                          }),
                                        )
                                      }
                                    >
                                      <Plus size={15} />
                                    </button>
                                  </div>
                                </div>
                              );
                            })}
                        </div>
                      ))}
                    </section>
                  );
                })}
              </div>
              <aside className="stack sidebar">
                <section className="card summary-card" id="meal-summary">
                  <div className="section-flex">
                    <div>
                      <h2>Your meal</h2>
                      <p className="muted small">
                        {selectedCount} items · {selected.length} restaurants
                      </p>
                    </div>
                    <ShoppingBag size={21} />
                  </div>
                  {selectedItems.map((b) => (
                    <div className="summary-restaurant" key={b.id}>
                      <strong>{b.menu?.restaurant.name}</strong>
                      {b.items.length ? (
                        b.items.map((i) => (
                          <div className="line" key={i.item.id}>
                            <span>
                              {i.quantity} × {i.item.name}
                            </span>
                            <span>
                              {rupees(i.item.pricePaise * i.quantity)}
                            </span>
                          </div>
                        ))
                      ) : (
                        <p className="muted small">Choose at least one item</p>
                      )}
                    </div>
                  ))}
                  <div className="total">
                    <span>Food subtotal</span>
                    <strong>{rupees(subtotal)}</strong>
                  </div>
                  <p className="muted small">
                    Demo prices. No payment is collected.
                  </p>
                  <button
                    className="primary wide"
                    disabled={!valid || working}
                    onClick={calculate}
                  >
                    {working ? "Calculating…" : "Compare delivery timing"}{" "}
                    <ArrowRight size={19} />
                  </button>
                </section>
                <section className="card preference-card">
                  <h3>Arrival preferences</h3>
                  <p className="muted small">
                    Choose how close you want the orders to arrive.
                  </p>
                  <ArrivalSlider
                    id="gap"
                    label="Arrival gap"
                    min={5}
                    max={20}
                    value={limits.gapMinutes}
                    onChange={(gapMinutes) =>
                      dispatch(actions.setLimits({ ...limits, gapMinutes }))
                    }
                  />
                  <ArrivalSlider
                    id="wait"
                    label="Maximum extra wait"
                    min={0}
                    max={15}
                    value={limits.maxExtraMinutes}
                    onChange={(maxExtraMinutes) =>
                      dispatch(
                        actions.setLimits({ ...limits, maxExtraMinutes }),
                      )
                    }
                  />
                  <div className="note">
                    <ShieldCheck size={17} /> We only suggest timing if it meets
                    your limits.
                  </div>
                </section>
              </aside>
            </div>
          </>
        ) : phase === "compare" && plan ? (
          <>
            <button
              className="text-button back"
              onClick={() => {
                setPhase("select");
                setError("");
              }}
            >
              <ArrowLeft size={17} /> Edit meal
            </button>
            <div className="intro compare-intro">
              <div>
                <p className="eyebrow">
                  <TimerReset size={15} /> DELIVERY TIMING
                </p>
                <h1>
                  Make it a <em>shared meal.</em>
                </h1>
                <p>
                  Compare estimated arrival times and choose what works for
                  everyone.
                </p>
              </div>
              {plan.candidate && (
                <div className="hero-stat">
                  <span>Within {plan.limits.gapMinutes} min</span>
                  <strong>{pct(plan.candidate.probability)}</strong>
                  <small>estimated chance together</small>
                </div>
              )}
            </div>
            <div className="layout">
              <div className="stack">
                <section className="card timing-card">
                  <div className="section-flex">
                    <h2>Compare your options</h2>
                    <span className="badge outline">Estimated arrivals</span>
                  </div>
                  <TimingOption
                    title="Regular delivery"
                    description="Both kitchens start immediately"
                    metrics={plan.baseline}
                    restaurants={session.baskets.map((b) => b.restaurant)}
                    target={plan.limits.gapMinutes}
                    max={timelineMax}
                    active={mode === "regular"}
                    onSelect={() => {
                      setMode("regular");
                      setConsent(false);
                    }}
                  />
                  <TimingOption
                    title="Eat Together"
                    description="Start the faster kitchen later"
                    metrics={plan.candidate}
                    restaurants={session.baskets.map((b) => b.restaurant)}
                    target={plan.limits.gapMinutes}
                    max={timelineMax}
                    active={mode === "sync"}
                    onSelect={() => {
                      if (plan.candidate) setMode("sync");
                    }}
                    recommended={!!plan.candidate}
                    unavailableReason={
                      !plan.candidate ? plan.reason : undefined
                    }
                  />
                  <div className="model-note">
                    <CircleDot size={15} /> Bars show estimated arrival ranges.
                    The marker shows the typical arrival time. These are demo
                    estimates and may change.
                  </div>
                </section>
                <section className="card explain-card">
                  <div className="explain-icon">
                    <Zap size={24} />
                  </div>
                  <div>
                    <h3>
                      {plan.candidate
                        ? "Why this timing works"
                        : "Why coordination is unavailable"}
                    </h3>
                    <p>
                      {plan.reason}{" "}
                      {plan.candidate &&
                        `The typical estimated gap improves from ${min(plan.baseline.medianGap)} to ${min(plan.candidate.medianGap)}.`}
                    </p>
                  </div>
                </section>
              </div>
              <aside className="stack sidebar">
                <section className="card summary-card" id="meal-summary">
                  <h2>Confirm delivery</h2>
                  <div className="confirm-choice">
                    <span className="small muted">Selected option</span>
                    <strong>
                      {mode === "sync" ? "Eat Together" : "Regular delivery"}
                    </strong>
                  </div>
                  {mode === "sync" && plan.candidate ? (
                    <>
                      <div className="metric-row">
                        <span>
                          Chance of arriving within {plan.limits.gapMinutes} min
                        </span>
                        <strong className="green">
                          {pct(plan.candidate.probability)}
                        </strong>
                      </div>
                      <div className="metric-row">
                        <span>90% of meals complete by</span>
                        <strong>{min(plan.candidate.p90Last)}</strong>
                      </div>
                      <label className="consent">
                        <input
                          type="checkbox"
                          checked={consent}
                          onChange={(e) => setConsent(e.target.checked)}
                        />
                        <span>
                          I accept that{" "}
                          {
                            session.baskets.find(
                              (b) =>
                                b.restaurant.id ===
                                plan.candidate?.legs.find((l) => l.offset > 0)
                                  ?.restaurantId,
                            )?.restaurant.name
                          }{" "}
                          starts about{" "}
                          <b>
                            {Math.max(
                              ...plan.candidate.legs.map((l) => l.offset),
                            )}{" "}
                            minutes later
                          </b>{" "}
                          so the orders can arrive closer together.
                        </span>
                      </label>
                    </>
                  ) : (
                    <>
                      <div className="metric-row">
                        <span>
                          Chance of arriving within {plan.limits.gapMinutes} min
                        </span>
                        <strong>{pct(plan.baseline.probability)}</strong>
                      </div>
                      <div className="metric-row">
                        <span>90% of meals complete by</span>
                        <strong>{min(plan.baseline.p90Last)}</strong>
                      </div>
                    </>
                  )}
                  <div className="total">
                    <span>Food subtotal</span>
                    <strong>
                      {rupees(
                        session.baskets.reduce((n, b) => n + b.totalPaise, 0),
                      )}
                    </strong>
                  </div>
                  <button
                    className="primary wide"
                    disabled={
                      working ||
                      (mode === "sync" && (!consent || !plan.candidate))
                    }
                    onClick={confirm}
                  >
                    {working ? "Confirming…" : "Confirm order"}{" "}
                    <ArrowRight size={18} />
                  </button>
                  <p className="muted small centered">
                    Demo checkout. No payment is collected.
                  </p>
                </section>
                <section className="card safety">
                  <ShieldCheck size={23} />
                  <div>
                    <h3>Freshness comes first</h3>
                    <p>
                      Timing changes only when an order has not started
                      preparation. If forecasts change, delivery continues
                      independently.
                    </p>
                  </div>
                </section>
              </aside>
            </div>
          </>
        ) : phase === "tracking" && execution ? (
          <Tracking
            session={session}
            execution={execution}
            working={working || playback.working}
            offline={playback.offline}
            onNewMeal={() => void initialize(true)}
          />
        ) : null}
        <footer>
          <span className="footer-brand">Eat Together</span>
          <span>Delivery estimates may change.</span>
          <button
            className="footer-demo-button"
            aria-haspopup="dialog"
            onClick={openDemo}
          >
            <Code2 size={15} /> Demo Tools
          </button>
        </footer>
      </main>
      <DemoTools
        open={demoOpen}
        onClose={closeDemo}
        integration={integration}
        session={session}
        paused={playbackPaused}
        onPause={setPlaybackPaused}
        busy={working || playback.working}
        error={playback.error}
        onCommand={playback.command}
        onReset={() => {
          closeDemo();
          void initialize(true);
        }}
      />
      {!loading && session && (
        <>
          {phase === "select" && (
            <div className="mobile-cart">
              <div>
                <strong>{rupees(subtotal)}</strong>
                <small>
                  {selectedCount} items · {selected.length} restaurants
                </small>
              </div>
              <button
                className="primary"
                disabled={!valid || working}
                onClick={calculate}
              >
                {working ? "Calculating…" : "Compare timing"}
                <ArrowRight size={17} />
              </button>
            </div>
          )}
          <nav className="bottom-nav" aria-label="Mobile navigation">
            <button
              className={phase === "select" ? "nav-active" : ""}
              onClick={goExplore}
              disabled={working || execution?.state === "active"}
            >
              <Compass size={21} />
              <span>{phase === "tracking" ? "New meal" : "Explore"}</span>
            </button>
            <button
              className={phase === "compare" ? "nav-active" : ""}
              onClick={goMeal}
            >
              <ShoppingBag size={21} />
              <span>Meal</span>
            </button>
            <button
              className={phase === "tracking" ? "nav-active" : ""}
              onClick={goMeal}
              disabled={phase !== "tracking"}
            >
              <ReceiptText size={21} />
              <span>Orders</span>
            </button>
          </nav>
        </>
      )}
    </div>
  );
}

function TimingOption({
  title,
  description,
  metrics,
  restaurants,
  target,
  max,
  active,
  onSelect,
  recommended,
  unavailableReason,
}: {
  title: string;
  description: string;
  metrics?: Metrics;
  restaurants: Restaurant[];
  target: number;
  max: number;
  active: boolean;
  onSelect: () => void;
  recommended?: boolean;
  unavailableReason?: string;
}) {
  return (
    <div
      className={`option ${active ? "selected" : ""} ${!metrics ? "unavailable" : ""}`}
    >
      <button
        type="button"
        className="option-head"
        disabled={!metrics}
        onClick={onSelect}
        aria-pressed={active}
      >
        <span className="radio">{active && <span />}</span>
        <div>
          <div className="option-title">
            <strong>{title}</strong>
            {recommended && (
              <span className="recommended">
                <Sparkles size={13} /> Recommended
              </span>
            )}
          </div>
          <p>{description}</p>
        </div>
        {metrics && (
          <div className="probability">
            <strong>{pct(metrics.probability)}</strong>
            <small>within {target} min</small>
          </div>
        )}
      </button>
      {metrics ? (
        <div className="timeline">
          <div className="axis">
            <span>Now</span>
            <span>{max / 4}m</span>
            <span>{max / 2}m</span>
            <span>{(max * 3) / 4}m</span>
            <span>{max}m</span>
          </div>
          {metrics.legs.map((leg, i) => {
            const restaurant = restaurants.find(
              (r) => r.id === leg.restaurantId,
            );
            return (
              <div className="timeline-row" key={leg.restaurantId}>
                <div className="timeline-label">
                  <span className={`legend-dot color-${i}`} />
                  <span>{restaurant?.name || leg.restaurantId}</span>
                  <b>{min(leg.p50)}</b>
                </div>
                <div className="track">
                  <div
                    className={`range color-${i}`}
                    style={{
                      left: `${(leg.p10 / max) * 100}%`,
                      width: `${((leg.p90 - leg.p10) / max) * 100}%`,
                    }}
                  />
                  <div
                    className={`point color-${i}`}
                    style={{ left: `${(leg.p50 / max) * 100}%` }}
                  />
                  <div className="grid-lines" />
                </div>
                {leg.offset > 0 && (
                  <small className="offset">Starts +{leg.offset} min</small>
                )}
              </div>
            );
          })}
          <div className="timeline-footer">
            <span>
              Typical gap <b>{min(metrics.medianGap)}</b>
            </span>
            <span>
              90% complete by <b>{min(metrics.p90Last)}</b>
            </span>
          </div>
        </div>
      ) : (
        <p className="unavailable-message">
          <AlertTriangle size={17} /> {unavailableReason}
        </p>
      )}
    </div>
  );
}
