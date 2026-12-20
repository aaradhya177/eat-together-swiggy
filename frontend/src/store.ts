import {
  configureStore,
  createSlice,
  type PayloadAction,
} from "@reduxjs/toolkit";
import { useDispatch, useSelector } from "react-redux";
import type { Integration, Limits, Menu, Restaurant, Session } from "./types";

export type Choices = Record<string, Record<string, number>>;
const initial = {
  session: null as Session | null,
  restaurants: [] as Restaurant[],
  menus: {} as Record<string, Menu>,
  choices: {} as Choices,
  selected: [] as string[],
  limits: { gapMinutes: 10, maxExtraMinutes: 5, budgetPaise: 0 } as Limits,
  integration: null as Integration | null,
};
const slice = createSlice({
  name: "checkout",
  initialState: initial,
  reducers: {
    setSession(state, action: PayloadAction<Session>) {
      state.session = action.payload;
    },
    hydrateSession(state, action: PayloadAction<Session>) {
      const session = action.payload;
      state.session = session;
      state.limits = session.limits;
      if (session.baskets.length) {
        state.selected = session.baskets.map((b) => b.restaurant.id);
        state.choices = Object.fromEntries(
          session.baskets.map((b) => [
            b.restaurant.id,
            Object.fromEntries(b.items.map((i) => [i.item.id, i.quantity])),
          ]),
        );
      } else {
        state.selected = [];
        state.choices = {};
      }
    },
    setRestaurants(state, action: PayloadAction<Restaurant[]>) {
      state.restaurants = action.payload;
    },
    setMenu(state, action: PayloadAction<Menu>) {
      state.menus[action.payload.restaurant.id] = action.payload;
    },
    setSelected(state, action: PayloadAction<string[]>) {
      state.selected = action.payload;
    },
    setQuantity(
      state,
      action: PayloadAction<{
        restaurantId: string;
        itemId: string;
        quantity: number;
      }>,
    ) {
      const { restaurantId, itemId, quantity } = action.payload;
      state.choices[restaurantId] ??= {};
      if (quantity > 0)
        state.choices[restaurantId][itemId] = Math.min(10, quantity);
      else delete state.choices[restaurantId][itemId];
    },
    setLimits(state, action: PayloadAction<Limits>) {
      state.limits = action.payload;
    },
    setIntegration(state, action: PayloadAction<Integration>) {
      state.integration = action.payload;
    },
  },
});
export const actions = slice.actions;
export const store = configureStore({ reducer: slice.reducer });
export type RootState = ReturnType<typeof store.getState>;
export const useAppSelector = useSelector.withTypes<RootState>();
export const useAppDispatch = useDispatch.withTypes<typeof store.dispatch>();

export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
): Promise<T> {
  const response = await fetch(`/api${path}`, {
    method,
    credentials: "same-origin",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await response
    .json()
    .catch(() => ({
      error: "The service is temporarily unavailable. Please try again.",
    }));
  if (!response.ok)
    throw new Error(data.error || `Request failed (${response.status})`);
  return data as T;
}
