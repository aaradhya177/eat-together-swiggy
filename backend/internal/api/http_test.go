package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"eat-together/backend/internal/domain"
	"eat-together/backend/internal/provider"
	"eat-together/backend/internal/store"
)

func TestCheckoutAndEventPersistence(t *testing.T) {
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "test.db"))
	uri := url.URL{Scheme: "file", Path: "/" + file}
	dsn := uri.String() + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	food, err := provider.NewMCP(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer food.Close()
	server := httptest.NewServer(New(db, food))
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	request := func(method, path string, body any, want int) domain.Session {
		t.Helper()
		raw, _ := json.Marshal(body)
		r, err := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var payload json.RawMessage
		if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, res.StatusCode, want, payload)
		}
		var session domain.Session
		if want < 300 {
			if err := json.Unmarshal(payload, &session); err != nil {
				t.Fatal(err)
			}
		}
		return session
	}
	initial := request("POST", "/api/sessions", nil, 201)
	path := "/api/sessions/" + initial.ID
	selection := map[string]any{"version": initial.Version, "limits": domain.Limits{GapMinutes: 10, MaxExtraMinutes: 5}, "baskets": []domain.SelectionBasket{
		{RestaurantID: "pizza-house", Items: []domain.Selection{{ItemID: "margherita", Quantity: 2}}},
		{RestaurantID: "biryani-kitchen", Items: []domain.Selection{{ItemID: "chicken", Quantity: 2}}},
	}}
	updated := request("PUT", path+"/baskets", selection, 200)
	request("PUT", path+"/baskets", selection, 409)
	plan := request("POST", path+"/plans", map[string]int{"version": updated.Version}, 200)
	if plan.Plan == nil || plan.Plan.Candidate == nil {
		t.Fatal("expected eligible candidate")
	}
	confirm := map[string]any{"planId": plan.Plan.ID, "version": plan.Version, "mode": "sync", "consent": false, "idempotencyKey": "confirm-1"}
	request("POST", path+"/confirm", confirm, 409)
	confirm["consent"] = true
	first := request("POST", path+"/confirm", confirm, 200)
	repeat := request("POST", path+"/confirm", confirm, 200)
	if first.Execution.ID != repeat.Execution.ID || len(first.Events) != len(repeat.Events) {
		t.Fatal("duplicate confirmation produced side effect")
	}
	if first.Execution.Legs[0].State != "queued" || first.Execution.Legs[1].State != "preparing" {
		t.Fatalf("invalid initial release: %+v", first.Execution.Legs)
	}
	delay := map[string]any{"kind": "delay", "restaurantId": "biryani-kitchen", "commandId": "delay-1"}
	after := request("POST", path+"/demo-events", delay, 200)
	again := request("POST", path+"/demo-events", delay, 200)
	if after.Execution.Fallback == "" || len(after.Events) != len(again.Events) || again.Execution.Legs[1].ETA != after.Execution.Legs[1].ETA {
		t.Fatal("fallback or idempotency failure")
	}
	cancel := map[string]any{"kind": "cancel", "restaurantId": "biryani-kitchen", "commandId": "cancel-1"}
	request("POST", path+"/demo-events", cancel, 200)
	finished := request("POST", path+"/demo-events", map[string]any{"kind": "advance", "targetMinute": 90}, 200)
	if finished.Execution.State != "partial" || finished.Execution.Legs[0].State != "delivered" {
		t.Fatalf("sibling order did not complete: %+v", finished.Execution)
	}
	count := 0
	for _, e := range finished.Events {
		if e.Type == "LegReleased" && e.RestaurantID == "pizza-house" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("pizza released %d times", count)
	}
	server.Close()
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server = httptest.NewServer(New(db, food))
	defer server.Close()
	reload := request("GET", path+"/status", nil, 200)
	if reload.Execution.ID != finished.Execution.ID || len(reload.Events) != len(finished.Events) {
		t.Fatal("state did not survive database reload")
	}
	stranger, err := http.Get(server.URL + path + "/status")
	if err != nil {
		t.Fatal(err)
	}
	defer stranger.Body.Close()
	if stranger.StatusCode != 401 {
		t.Fatalf("unauthorized status: %d", stranger.StatusCode)
	}
}
