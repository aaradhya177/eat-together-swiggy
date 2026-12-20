package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"eat-together/backend/internal/domain"
	"eat-together/backend/internal/fulfillment"
	"eat-together/backend/internal/planner"
	"eat-together/backend/internal/provider"
	"eat-together/backend/internal/store"
)

const cookieName = "eat_together_owner"

type Server struct {
	store *store.Store
	food  provider.FoodProvider
}

func New(db *store.Store, food provider.FoodProvider) http.Handler {
	s := &Server{store: db, food: food}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, map[string]string{"status": "ok", "mode": "local simulation"})
	})
	mux.HandleFunc("GET /api/integration", func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, s.food.Integration()) })
	mux.HandleFunc("GET /api/restaurants", s.restaurants)
	mux.HandleFunc("GET /api/restaurants/{restaurantId}/menu", s.menu)
	mux.HandleFunc("POST /api/sessions", s.create)
	mux.HandleFunc("PUT /api/sessions/{id}/baskets", s.baskets)
	mux.HandleFunc("POST /api/sessions/{id}/plans", s.plans)
	mux.HandleFunc("POST /api/sessions/{id}/confirm", s.confirm)
	mux.HandleFunc("GET /api/sessions/{id}/status", s.status)
	mux.HandleFunc("POST /api/sessions/{id}/demo-events", s.events)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != "GET" && r.Method != "HEAD" {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host {
					fail(w, 403, errors.New("cross-origin mutation denied"))
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("response encode: %v", err)
	}
}
func fail(w http.ResponseWriter, status int, err error) {
	respond(w, status, map[string]string{"error": err.Error()})
}
func decode(w http.ResponseWriter, r *http.Request, d any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(d); err != nil {
		fail(w, 400, errors.New("invalid request: "+err.Error()))
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		fail(w, 400, errors.New("expected a single JSON object"))
		return false
	}
	return true
}

func owner(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) != 32 {
		return ""
	}
	return c.Value
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	token := owner(r)
	if token == "" {
		token = store.ID()
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteStrictMode, MaxAge: 86400})
	}
	v, err := s.store.Create(r.Context(), token)
	if err != nil {
		fail(w, 500, errors.New("could not create session"))
		return
	}
	respond(w, 201, v)
}

func (s *Server) restaurants(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("query")
	if len(q) > 100 {
		fail(w, 400, errors.New("query too long"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	list, err := s.food.SearchRestaurants(ctx, q)
	if err != nil {
		fail(w, 503, errors.New("MCP search unavailable"))
		return
	}
	respond(w, 200, map[string]any{"restaurants": list, "source": provider.Source})
}

func (s *Server) menu(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	m, err := s.food.GetMenu(ctx, r.PathValue("restaurantId"))
	if err != nil {
		fail(w, 404, err)
		return
	}
	respond(w, 200, map[string]any{"menu": m, "source": provider.Source})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if owner(r) == "" {
		fail(w, 401, errors.New("session owner required"))
		return
	}
	v, err := s.store.Get(r.Context(), r.PathValue("id"), owner(r))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	respond(w, 200, v)
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		fail(w, 404, err)
		return
	}
	fail(w, 409, err)
}

func (s *Server) mutate(w http.ResponseWriter, r *http.Request, fn func(*domain.Session) error) {
	if owner(r) == "" {
		fail(w, 401, errors.New("session owner required"))
		return
	}
	v, err := s.store.Update(r.Context(), r.PathValue("id"), owner(r), fn)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	respond(w, 200, v)
}

func (s *Server) baskets(w http.ResponseWriter, r *http.Request) {
	if owner(r) == "" {
		fail(w, 401, errors.New("session owner required"))
		return
	}
	var req struct {
		Version int                      `json:"version"`
		Baskets []domain.SelectionBasket `json:"baskets"`
		Limits  domain.Limits            `json:"limits"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.Baskets) != 2 || req.Baskets[0].RestaurantID == req.Baskets[1].RestaurantID {
		fail(w, 400, errors.New("select two restaurants"))
		return
	}
	if req.Limits.GapMinutes < 5 || req.Limits.GapMinutes > 20 || req.Limits.MaxExtraMinutes < 0 || req.Limits.MaxExtraMinutes > 15 || req.Limits.BudgetPaise < 0 {
		fail(w, 400, errors.New("invalid meal limits"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	baskets := make([]domain.Basket, 0, 2)
	total := 0
	for _, selected := range req.Baskets {
		menu, err := s.food.GetMenu(ctx, selected.RestaurantID)
		if err != nil {
			fail(w, 400, err)
			return
		}
		if len(selected.Items) == 0 || len(selected.Items) > 20 {
			fail(w, 400, errors.New("choose items from each restaurant"))
			return
		}
		b := domain.Basket{Restaurant: menu.Restaurant, QuoteUntil: time.Now().UTC().Add(10 * time.Minute), Source: provider.Source}
		available := map[string]domain.Item{}
		seen := map[string]bool{}
		for _, category := range menu.Categories {
			for _, item := range category.Items {
				available[item.ID] = item
			}
		}
		for _, sel := range selected.Items {
			item, ok := available[sel.ItemID]
			if !ok || !item.InStock || seen[sel.ItemID] || sel.Quantity < 1 || sel.Quantity > 10 {
				fail(w, 400, errors.New("invalid or unavailable item or quantity"))
				return
			}
			seen[sel.ItemID] = true
			b.Items = append(b.Items, domain.BasketItem{Item: item, Quantity: sel.Quantity})
			b.TotalPaise += item.PricePaise * sel.Quantity
		}
		total += b.TotalPaise
		baskets = append(baskets, b)
	}
	if req.Limits.BudgetPaise > 0 && total > req.Limits.BudgetPaise {
		fail(w, 400, errors.New("selection exceeds the optional food subtotal budget"))
		return
	}
	s.mutate(w, r, func(v *domain.Session) error {
		if v.Execution != nil {
			return errors.New("order already confirmed")
		}
		if req.Version != v.Version {
			return errors.New("basket version changed; refresh")
		}
		v.Baskets = baskets
		v.Limits = req.Limits
		v.Version++
		v.Plan = nil
		return nil
	})
}

func (s *Server) plans(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version int `json:"version"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.mutate(w, r, func(v *domain.Session) error {
		if v.Execution != nil || v.Version != req.Version || len(v.Baskets) != 2 {
			return errors.New("select current baskets before planning")
		}
		inputs := make([]planner.Input, 0, 2)
		expiry := time.Now().UTC().Add(5 * time.Minute)
		for _, b := range v.Baskets {
			if b.Restaurant.AvailabilityStatus != "OPEN" || !time.Now().Before(b.QuoteUntil) {
				return errors.New("quote expired or restaurant unavailable")
			}
			if b.QuoteUntil.Before(expiry) {
				expiry = b.QuoteUntil
			}
			inputs = append(inputs, planner.Input{ID: b.Restaurant.ID, Median: float64(b.Restaurant.DeliveryTimeMinutes), Sigma: provider.Sigma(b.Restaurant.ID)})
		}
		p, err := planner.Optimize(inputs, v.Limits)
		if err != nil {
			return err
		}
		p.ID = store.ID()
		p.Version = v.Version
		p.ExpiresAt = expiry
		v.Plan = &p
		return nil
	})
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlanID  string `json:"planId"`
		Version int    `json:"version"`
		Mode    string `json:"mode"`
		Key     string `json:"idempotencyKey"`
		Consent bool   `json:"consent"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.mutate(w, r, func(v *domain.Session) error {
		return fulfillment.Confirm(v, req.PlanID, req.Version, req.Mode, req.Key, req.Consent)
	})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind         string `json:"kind"`
		Target       int    `json:"targetMinute"`
		RestaurantID string `json:"restaurantId"`
		CommandID    string `json:"commandId"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.mutate(w, r, func(v *domain.Session) error {
		if req.Kind == "advance" {
			return fulfillment.Advance(v, req.Target)
		}
		if strings.TrimSpace(req.RestaurantID) == "" {
			return fmt.Errorf("restaurant ID required")
		}
		return fulfillment.Disrupt(v, req.Kind, req.RestaurantID, req.CommandID)
	})
}
