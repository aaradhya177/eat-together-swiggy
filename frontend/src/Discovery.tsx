import { useState } from "react";
import {
  ArrowRight,
  Check,
  Clock3,
  Search,
  SlidersHorizontal,
  X,
} from "lucide-react";
import type { Menu, Restaurant } from "./types";

const cuisineOptions = ["All", "Pizza", "Biryani", "Asian", "North Indian"];

export function FoodPhoto({
  imageKey,
  label,
  className = "",
}: {
  imageKey: string;
  label: string;
  className?: string;
}) {
  return (
    <div
      className={`food-photo photo-${imageKey} ${className}`}
      role="img"
      aria-label={label}
    />
  );
}

type DiscoveryProps = {
  restaurants: Restaurant[];
  menus: Record<string, Menu>;
  selected: string[];
  busy: boolean;
  vegetarian: boolean;
  onVegetarian: (value: boolean) => void;
  onReplace: (slot: number, id: string) => Promise<void>;
};

export default function Discovery({
  restaurants,
  menus,
  selected,
  busy,
  vegetarian,
  onVegetarian,
  onReplace,
}: DiscoveryProps) {
  const [query, setQuery] = useState("");
  const [cuisine, setCuisine] = useState("All");
  const [pending, setPending] = useState<Restaurant | null>(null);
  const [fastOnly, setFastOnly] = useState(false);
  const needle = query.trim().toLowerCase();
  const visible = restaurants.filter((restaurant) => {
    const items =
      menus[restaurant.id]?.categories.flatMap((category) => category.items) ??
      [];
    const searchable = [
      restaurant.name,
      ...restaurant.cuisines,
      ...items
        .filter((item) => !vegetarian || item.veg)
        .map((item) => `${item.name} ${item.description}`),
    ]
      .join(" ")
      .toLowerCase();
    return (
      (!needle || searchable.includes(needle)) &&
      (cuisine === "All" || restaurant.cuisines.includes(cuisine)) &&
      (!fastOnly || restaurant.deliveryTimeMinutes <= 30) &&
      (!vegetarian || items.some((item) => item.veg && item.inStock))
    );
  });

  function selectRestaurant(restaurant: Restaurant) {
    if (selected.includes(restaurant.id)) {
      document
        .getElementById(`menu-${restaurant.id}`)
        ?.scrollIntoView({ behavior: "smooth", block: "start" });
      return;
    }
    setPending(restaurant);
  }

  async function replace(slot: number) {
    if (!pending) return;
    const id = pending.id;
    await onReplace(slot, id);
    setPending(null);
  }

  return (
    <section
      className="discovery"
      id="discover"
      aria-labelledby="discovery-title"
    >
      <div className="section-flex discovery-heading">
        <div>
          <h2 id="discovery-title">What are you craving?</h2>
          <p className="muted">
            Choose from restaurants near your shared location.
          </p>
        </div>
        <span className="catalog-count">{restaurants.length} restaurants</span>
      </div>
      <div className="search-box">
        <Search size={21} aria-hidden="true" />
        <input
          aria-label="Search restaurants or dishes"
          type="search"
          value={query}
          placeholder="Search pizzas, biryani, restaurants…"
          onChange={(e) => setQuery(e.target.value)}
        />
        {!!query && (
          <button
            className="icon-button"
            aria-label="Clear search"
            onClick={() => setQuery("")}
          >
            <X size={19} />
          </button>
        )}
      </div>
      <div className="filter-row" aria-label="Restaurant filters">
        <button
          className={`filter-chip ${fastOnly ? "filter-active" : ""}`}
          aria-pressed={fastOnly}
          onClick={() => setFastOnly(!fastOnly)}
        >
          <SlidersHorizontal size={15} /> Under 30 min
        </button>
        <button
          className={`filter-chip ${vegetarian ? "filter-active veg-active" : ""}`}
          aria-pressed={vegetarian}
          onClick={() => onVegetarian(!vegetarian)}
        >
          <span className="food-dot veg" /> Veg options
        </button>
        <span className="filter-divider" />
        {cuisineOptions.map((option) => (
          <button
            key={option}
            className={`filter-chip ${cuisine === option ? "filter-active" : ""}`}
            aria-pressed={cuisine === option}
            onClick={() => setCuisine(option)}
          >
            {option}
          </button>
        ))}
      </div>
      {visible.length ? (
        <div className="restaurant-grid">
          {visible.map((restaurant) => {
            const isSelected = selected.includes(restaurant.id);
            const menuItems =
              menus[restaurant.id]?.categories
                .flatMap((category) => category.items)
                .filter((item) => item.inStock && (!vegetarian || item.veg)) ??
              [];
            const price = menuItems.length
              ? Math.min(...menuItems.map((item) => item.pricePaise))
              : null;
            return (
              <button
                key={restaurant.id}
                className={`discover-card ${isSelected ? "restaurant-selected" : ""}`}
                disabled={busy}
                onClick={() => selectRestaurant(restaurant)}
                aria-label={`${isSelected ? "View menu for" : "Choose"} ${restaurant.name}`}
              >
                <div className="discover-photo-wrap">
                  <FoodPhoto
                    imageKey={restaurant.imageKey}
                    label={`Food from ${restaurant.name}`}
                  />
                  {isSelected && (
                    <span className="selected-tag">
                      <Check size={13} strokeWidth={3} /> In your meal
                    </span>
                  )}
                </div>
                <div className="discover-card-body">
                  <h3>{restaurant.name}</h3>
                  <div className="restaurant-facts">
                    <Clock3 size={14} />
                    <strong>{restaurant.deliveryTimeRange}</strong>
                    <span>· {restaurant.distanceKm} km</span>
                  </div>
                  <p>{restaurant.cuisines.join(" · ")}</p>
                  <div className="discover-action">
                    <span>
                      {price !== null ? `From ₹${price / 100}` : "View menu"}
                    </span>
                    <span>
                      {isSelected ? "Menu" : "Choose"} <ArrowRight size={14} />
                    </span>
                  </div>
                </div>
              </button>
            );
          })}
        </div>
      ) : (
        <div className="discovery-empty">
          <Search size={28} />
          <h3>No matches found</h3>
          <p>Try another dish, cuisine or delivery filter.</p>
          <button
            className="text-button"
            onClick={() => {
              setQuery("");
              setCuisine("All");
              setFastOnly(false);
              onVegetarian(false);
            }}
          >
            Clear filters
          </button>
        </div>
      )}
      {pending && (
        <div
          className="replacement-panel"
          role="region"
          aria-label="Replace a restaurant"
        >
          <div>
            <strong>Add {pending.name} to your meal</strong>
            <p>Choose which of your two restaurants to replace.</p>
          </div>
          <div className="replacement-actions">
            {selected.map((id, slot) => (
              <button
                key={id}
                className="outline-button"
                disabled={busy}
                onClick={() => void replace(slot)}
              >
                Replace{" "}
                {restaurants.find((r) => r.id === id)?.name ||
                  `restaurant ${slot + 1}`}
              </button>
            ))}
            <button
              className="icon-button"
              aria-label="Cancel restaurant replacement"
              onClick={() => setPending(null)}
            >
              <X size={20} />
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
