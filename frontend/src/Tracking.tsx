import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Clock3,
  MapPin,
  ReceiptText,
  ShoppingBag,
  Utensils,
  ArrowRight,
  Truck,
} from "lucide-react";
import { FoodPhoto } from "./Discovery";
import type { Execution, Leg, Restaurant, Session } from "./types";

const stages = ["Order placed", "Preparing", "On the way", "Delivered"];
const stageIndex: Record<Leg["state"], number> = {
  queued: 0,
  preparing: 1,
  on_the_way: 2,
  delivered: 3,
  cancelled: -1,
};
const money = (amount: number) => `₹${(amount / 100).toLocaleString("en-IN")}`;

function OrderLeg({
  leg,
  restaurant,
  clock,
}: {
  leg: Leg;
  restaurant?: Restaurant;
  clock: number;
}) {
  const cancelled = leg.state === "cancelled";
  const delivered = leg.state === "delivered";
  const stage = stageIndex[leg.state];
  const remaining = Math.max(0, Math.ceil(leg.eta - clock));
  const message = {
    queued: "Your order is scheduled to start preparation at the right time.",
    preparing: "The kitchen is preparing your food.",
    on_the_way: "Your food has been picked up and is on its way.",
    delivered: "Your food has arrived at the delivery location.",
    cancelled: "This restaurant's order has been cancelled.",
  }[leg.state];

  return (
    <article className="customer-leg">
      <div className="customer-leg-header">
        {restaurant ? (
          <FoodPhoto
            imageKey={restaurant.imageKey}
            label={`${restaurant.name} signature food`}
            className="tracking-food-photo"
          />
        ) : (
          <div className="tracking-food-photo tracking-food-placeholder">
            <Utensils size={23} />
          </div>
        )}
        <div className="customer-leg-title">
          <h3>{leg.name}</h3>
          <span
            className={`customer-leg-status ${delivered ? "status-delivered" : cancelled ? "status-cancelled" : ""}`}
            aria-live="polite"
          >
            {delivered && <CheckCircle2 size={15} />}
            {cancelled && <AlertTriangle size={15} />}
            {cancelled ? "Cancelled" : stages[stage]}
          </span>
        </div>
        <div className="customer-leg-eta">
          <strong>
            {delivered
              ? "Arrived"
              : cancelled
                ? "—"
                : remaining === 0
                  ? "Due now"
                  : `${remaining} min`}
          </strong>
          {!delivered && !cancelled && <small>Estimated arrival</small>}
        </div>
      </div>
      {!cancelled && (
        <ol
          className="delivery-steps"
          aria-label={`${leg.name} delivery progress`}
        >
          {stages.map((label, index) => (
            <li
              key={label}
              className={
                index < stage ? "done" : index === stage ? "current" : ""
              }
              aria-current={index === stage ? "step" : undefined}
            >
              <span className="delivery-step-dot">
                {index <= stage ? (
                  <Check size={14} strokeWidth={2.7} />
                ) : (
                  <span />
                )}
              </span>
              <span>{label}</span>
            </li>
          ))}
        </ol>
      )}
      <p className="customer-leg-message">{message}</p>
    </article>
  );
}

export default function Tracking({
  session,
  execution,
  onNewMeal,
  working,
  offline,
}: {
  session: Session;
  execution: Execution;
  onNewMeal: () => void;
  working: boolean;
  offline: boolean;
}) {
  const active = execution.legs.filter(
    (leg) => leg.state !== "delivered" && leg.state !== "cancelled",
  );
  const delivered = execution.legs.filter((leg) => leg.state === "delivered");
  const cancelled = execution.legs.filter((leg) => leg.state === "cancelled");
  const complete = execution.state === "complete";
  const partial = execution.state === "partial";
  const synchronized = execution.mode === "sync" && !execution.fallback;
  const remaining = active.length
    ? Math.max(0, ...active.map((leg) => Math.ceil(leg.eta - execution.clock)))
    : 0;
  const arrivalTimes = execution.legs
    .filter((leg) => leg.state !== "cancelled")
    .map((leg) => leg.deliveredAt ?? leg.eta);
  const gap =
    arrivalTimes.length === 2
      ? Math.round(Math.abs(arrivalTimes[0] - arrivalTimes[1]))
      : undefined;
  const latestDelay = [...session.events]
    .reverse()
    .find((event) => event.type === "LegDelayed");
  const delayed =
    latestDelay &&
    active.some((leg) => leg.restaurantId === latestDelay.restaurantId);
  const allOnWay =
    active.length > 0 && active.every((leg) => leg.state === "on_the_way");
  const anyCancelled = cancelled.length > 0;
  const headline = complete
    ? "Your meal has arrived."
    : partial
      ? delivered.length
        ? "Your meal has an update."
        : "Your orders were cancelled."
      : allOnWay
        ? "Your food is on the way."
        : anyCancelled
          ? "Your meal has an update."
          : synchronized
            ? "Your meal is coming together."
            : "Your delivery is in progress.";

  return (
    <>
      <section
        className="customer-tracking-hero"
        aria-labelledby="tracking-title"
      >
        <div className="tracking-hero-copy">
          <div className="eyebrow">
            <span className="tracking-live-dot" /> ORDER TRACKING{" "}
            <span className="tracking-demo-badge">Demo order</span>
          </div>
          <h1 id="tracking-title">{headline}</h1>
          <p>
            {complete
              ? "Enjoy your food together!"
              : partial
                ? "Your order status and details are shown below."
                : synchronized
                  ? "We're coordinating the two restaurants so your food arrives closer together."
                  : "Your restaurants are delivering independently. Follow each order below."}
          </p>
        </div>
        <div className="tracking-hero-eta" aria-live="off">
          {complete ? (
            <>
              <CheckCircle2 size={23} />
              <div>
                <small>Both meals delivered</small>
                <strong>
                  {gap === 0 ? "Together" : `${gap ?? 0} min apart`}
                </strong>
              </div>
            </>
          ) : partial ? (
            <>
              <ReceiptText size={23} />
              <div>
                <small>Delivery status</small>
                <strong>
                  {delivered.length} of {execution.legs.length} arrived
                </strong>
              </div>
            </>
          ) : (
            <>
              <Clock3 size={23} />
              <div>
                <small>
                  {active.length > 1
                    ? "Last order arriving in"
                    : "Estimated arrival in"}
                </small>
                <strong>
                  {remaining === 0 ? "Due now" : `${remaining} min`}
                </strong>
              </div>
            </>
          )}
        </div>
      </section>
      {(offline || execution.fallback || anyCancelled || delayed) && (
        <div className="tracking-notices" aria-live="polite">
          {offline && (
            <div className="warning">
              <AlertTriangle size={20} />
              <div>
                <strong>Reconnecting to order updates</strong>
                <p>
                  We'll refresh your delivery status as soon as the connection
                  returns.
                </p>
              </div>
            </div>
          )}
          {anyCancelled && (
            <div className="warning">
              <AlertTriangle size={20} />
              <div>
                <strong>
                  {cancelled.length === execution.legs.length
                    ? "Your orders were cancelled"
                    : "A restaurant cancelled its order"}
                </strong>
                <p>
                  {cancelled.map((leg) => leg.name).join(" and ")}{" "}
                  {cancelled.length === 1 ? "is" : "are"} unable to complete the
                  order.
                  {active.length ? " Your remaining order will continue." : ""}
                </p>
              </div>
            </div>
          )}
          {!anyCancelled && (execution.fallback || delayed) && (
            <div className="warning">
              <AlertTriangle size={20} />
              <div>
                <strong>Delivery timing changed</strong>
                <p>
                  {execution.fallback
                    ? "Your orders will continue independently. Updated arrival estimates are shown below."
                    : "One kitchen needs more time. We've updated your estimated arrival."}
                </p>
              </div>
            </div>
          )}
        </div>
      )}
      <div className="layout tracking-layout">
        <div className="stack">
          <section
            className="card customer-orders"
            id="meal-summary"
            aria-labelledby="order-timeline-title"
          >
            <div className="section-flex customer-orders-heading">
              <div>
                <h2 id="order-timeline-title">Order timeline</h2>
                <p className="muted small">
                  Follow your deliveries from each restaurant.
                </p>
              </div>
              <span className={`badge ${complete ? "good" : "outline"}`}>
                {complete
                  ? "All delivered"
                  : partial
                    ? "Closed"
                    : "In progress"}
              </span>
            </div>
            {execution.legs.map((leg) => (
              <OrderLeg
                key={leg.restaurantId}
                leg={leg}
                restaurant={
                  session.baskets.find(
                    (basket) => basket.restaurant.id === leg.restaurantId,
                  )?.restaurant
                }
                clock={execution.clock}
              />
            ))}
            {complete && gap !== undefined && (
              <div className="success-banner">
                <CheckCircle2 size={22} />
                <div>
                  <b>
                    {gap === 0
                      ? "Your orders arrived together"
                      : `Your orders arrived ${gap} minutes apart`}
                  </b>
                  <small>
                    {gap === 0
                      ? "Both deliveries arrived at the same time."
                      : "Both deliveries are now complete."}
                  </small>
                </div>
              </div>
            )}
          </section>
          <section className="card tracking-delivery">
            <div className="tracking-detail-icon">
              <MapPin size={23} />
            </div>
            <div>
              <h3>Delivering to</h3>
              <strong>Campus common room</strong>
              <p className="small muted">Shared delivery location</p>
            </div>
          </section>
        </div>
        <aside className="stack sidebar tracking-sidebar">
          <section className="card tracking-plan-card">
            <div className="section-flex">
              <h2>Delivery plan</h2>
              <Truck size={21} />
            </div>
            <div className="tracking-plan-mode">
              <span className="small muted">Delivery option</span>
              <strong>
                {synchronized ? "Eat Together" : execution.fallback ? "Independent delivery" : "Regular delivery"}
              </strong>
            </div>
            {gap !== undefined && (
              <div className="metric-row">
                <span>
                  {complete ? "Arrival gap" : "Estimated arrival gap"}
                </span>
                <strong>{gap === 0 ? "Together" : `${gap} min`}</strong>
              </div>
            )}
            {synchronized && !complete && session.plan && (
              <div className="metric-row">
                <span>Your arrival preference</span>
                <strong>Within {session.plan.limits.gapMinutes} min</strong>
              </div>
            )}
            <p className="tracking-plan-note">
              {synchronized
                ? "Each restaurant fulfills its own order. Arrival estimates may change."
                : "Each restaurant follows its own delivery timeline."}
            </p>
          </section>
          <section className="card tracking-receipt">
            <div className="section-flex">
              <h2>Order details</h2>
              <ShoppingBag size={21} />
            </div>
            {session.baskets.map((basket) => (
              <div className="summary-restaurant" key={basket.restaurant.id}>
                <strong>
                  {basket.restaurant.name}
                  {cancelled.some(
                    (leg) => leg.restaurantId === basket.restaurant.id,
                  ) && (
                    <small className="customer-leg-status status-cancelled">
                      {" "}
                      · Cancelled
                    </small>
                  )}
                </strong>
                {basket.items.map(({ item, quantity }) => (
                  <div className="line" key={item.id}>
                    <span>
                      {quantity} × {item.name}
                    </span>
                    <span>{money(quantity * item.pricePaise)}</span>
                  </div>
                ))}
              </div>
            ))}
            <div className="total">
              <span>
                {anyCancelled ? "Original food subtotal" : "Food subtotal"}
              </span>
              <strong>
                {money(
                  session.baskets.reduce(
                    (sum, basket) => sum + basket.totalPaise,
                    0,
                  ),
                )}
              </strong>
            </div>
            <p className="muted small">Demo order. No payment was collected.</p>
            {execution.state !== "active" && <button
              className="primary wide"
              disabled={working}
              onClick={onNewMeal}
            >
              Start a new meal <ArrowRight size={17} />
            </button>}
          </section>
        </aside>
      </div>
    </>
  );
}
