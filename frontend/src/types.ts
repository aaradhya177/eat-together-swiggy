export type Restaurant = {
  id: string;
  name: string;
  cuisines: string[];
  deliveryTimeMinutes: number;
  deliveryTimeRange: string;
  distanceKm: number;
  availabilityStatus: string;
  imageKey: string;
};
export type Item = {
  id: string;
  name: string;
  description: string;
  pricePaise: number;
  inStock: boolean;
  veg: boolean;
};
export type Menu = {
  restaurant: Restaurant;
  categories: { name: string; items: Item[] }[];
};
export type Basket = {
  restaurant: Restaurant;
  items: { item: Item; quantity: number }[];
  totalPaise: number;
  quoteUntil: string;
  source: string;
};
export type Limits = {
  gapMinutes: number;
  maxExtraMinutes: number;
  budgetPaise: number;
};
export type LegForecast = {
  restaurantId: string;
  offset: number;
  p10: number;
  p50: number;
  p90: number;
};
export type Metrics = {
  probability: number;
  medianGap: number;
  p90Gap: number;
  p90Last: number;
  legs: LegForecast[];
};
export type Plan = {
  id: string;
  version: number;
  expiresAt: string;
  baseline: Metrics;
  candidate?: Metrics;
  bestAttempt?: Metrics;
  reason: string;
  samples: number;
  seed: number;
  source: string;
  limits: Limits;
};
export type Leg = {
  restaurantId: string;
  name: string;
  state: "queued" | "preparing" | "on_the_way" | "delivered" | "cancelled";
  releaseAt: number;
  eta: number;
  deliveredAt?: number;
  releasedAt?: number;
};
export type Execution = {
  id: string;
  mode: "regular" | "sync";
  planId: string;
  clock: number;
  state: "active" | "complete" | "partial";
  fallback?: string;
  legs: Leg[];
};
export type Event = {
  id: string;
  executionId: string;
  sequence: number;
  type: string;
  restaurantId?: string;
  minute: number;
  message: string;
};
export type Session = {
  id: string;
  version: number;
  baskets: Basket[];
  limits: Limits;
  plan?: Plan;
  execution?: Execution;
  events: Event[];
};
export type Integration = {
  source: string;
  protocol: string;
  tools: string[];
  calls: number;
};
