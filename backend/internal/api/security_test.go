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
	"strings"
	"testing"
	"time"

	"eat-together/backend/internal/domain"
	"eat-together/backend/internal/provider"
	"eat-together/backend/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store, *provider.MCPProvider) {
	t.Helper()
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "sec.db"))
	uri := url.URL{Scheme: "file", Path: "/" + file}
	db, err := store.Open(uri.String())
	if err != nil {
		t.Fatal(err)
	}
	food, err := provider.NewMCP(context.Background())
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(db, food))
	t.Cleanup(func() {
		srv.Close()
		food.Close()
		_ = db.Close()
	})
	return srv, db, food
}

func doJSON(t *testing.T, client *http.Client, method, fullURL string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var buf *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		buf = bytes.NewReader(raw)
	} else {
		buf = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, fullURL, buf)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(res.Body)
	return res, out.Bytes()
}

func TestSessionIsolationAndIDOR(t *testing.T) {
	srv, _, _ := newTestServer(t)
	jarA, _ := cookiejar.New(nil)
	jarB, _ := cookiejar.New(nil)
	clientA := &http.Client{Jar: jarA}
	clientB := &http.Client{Jar: jarB}
	anon := &http.Client{}

	res, body := doJSON(t, clientA, "POST", srv.URL+"/api/sessions", nil, nil)
	if res.StatusCode != 201 {
		t.Fatalf("create A: %d %s", res.StatusCode, body)
	}
	var sessA domain.Session
	_ = json.Unmarshal(body, &sessA)

	res, body = doJSON(t, clientB, "POST", srv.URL+"/api/sessions", nil, nil)
	if res.StatusCode != 201 {
		t.Fatalf("create B: %d %s", res.StatusCode, body)
	}
	var sessB domain.Session
	_ = json.Unmarshal(body, &sessB)

	// Session A can read A; Session B can read B.
	if r, _ := doJSON(t, clientA, "GET", srv.URL+"/api/sessions/"+sessA.ID+"/status", nil, nil); r.StatusCode != 200 {
		t.Fatalf("A read A got %d", r.StatusCode)
	}
	if r, _ := doJSON(t, clientB, "GET", srv.URL+"/api/sessions/"+sessB.ID+"/status", nil, nil); r.StatusCode != 200 {
		t.Fatalf("B read B got %d", r.StatusCode)
	}

	// Cross-session read and mutations must fail closed (404).
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{"GET", "/status", nil},
		{"PUT", "/baskets", map[string]any{"version": 1, "baskets": []any{}}},
		{"POST", "/plans", map[string]any{"version": 1}},
		{"POST", "/confirm", map[string]any{"planId": "fake", "version": 1, "mode": "regular", "consent": true, "idempotencyKey": "k"}},
		{"POST", "/demo-events", map[string]any{"kind": "advance", "targetMinute": 1}},
	} {
		r, _ := doJSON(t, clientA, tc.method, srv.URL+"/api/sessions/"+sessB.ID+tc.path, tc.body, nil)
		if r.StatusCode != 404 {
			t.Errorf("A -> B %s %s got %d, want 404", tc.method, tc.path, r.StatusCode)
		}
		rAnon, _ := doJSON(t, anon, tc.method, srv.URL+"/api/sessions/"+sessA.ID+tc.path, tc.body, nil)
		if rAnon.StatusCode != 401 {
			t.Errorf("anon -> A %s %s got %d, want 401", tc.method, tc.path, rAnon.StatusCode)
		}
	}

	// Arbitrary non-hex 32-byte owner cookie must be rejected as unauthenticated (401).
	badReq, _ := http.NewRequest("GET", srv.URL+"/api/sessions/"+sessA.ID+"/status", nil)
	badReq.AddCookie(&http.Cookie{Name: defaultCookieName, Value: strings.Repeat("Z", 32)})
	badRes, err := anon.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	badRes.Body.Close()
	if badRes.StatusCode != 401 {
		t.Fatalf("non-hex owner cookie got %d, want 401", badRes.StatusCode)
	}
}

func TestBasketsOwnershipCheckedBeforeMCPAndConfirmationKeyHidden(t *testing.T) {
	srv, _, food := newTestServer(t)
	jarA, _ := cookiejar.New(nil)
	jarB, _ := cookiejar.New(nil)
	clientA := &http.Client{Jar: jarA}
	clientB := &http.Client{Jar: jarB}

	_, bodyA := doJSON(t, clientA, "POST", srv.URL+"/api/sessions", nil, nil)
	var sessA domain.Session
	_ = json.Unmarshal(bodyA, &sessA)
	_, _ = doJSON(t, clientB, "POST", srv.URL+"/api/sessions", nil, nil)

	callsBefore := food.Integration().Calls
	res, _ := doJSON(t, clientB, "PUT", srv.URL+"/api/sessions/"+sessA.ID+"/baskets", map[string]any{
		"version": 1,
		"limits":  domain.Limits{GapMinutes: 10, MaxExtraMinutes: 5},
		"baskets": []domain.SelectionBasket{
			{RestaurantID: "pizza-house", Items: []domain.Selection{{ItemID: "margherita", Quantity: 1}}},
			{RestaurantID: "biryani-kitchen", Items: []domain.Selection{{ItemID: "chicken", Quantity: 1}}},
		},
	}, nil)
	if res.StatusCode != 404 {
		t.Fatalf("B mutating A baskets got %d, want 404", res.StatusCode)
	}
	if food.Integration().Calls != callsBefore {
		t.Fatalf("unauthorized basket request triggered MCP calls: before=%d after=%d", callsBefore, food.Integration().Calls)
	}

	// Verify confirmationKey is not leaked in JSON responses.
	_, upd := doJSON(t, clientA, "PUT", srv.URL+"/api/sessions/"+sessA.ID+"/baskets", map[string]any{
		"version": 1,
		"limits":  domain.Limits{GapMinutes: 10, MaxExtraMinutes: 5},
		"baskets": []domain.SelectionBasket{
			{RestaurantID: "pizza-house", Items: []domain.Selection{{ItemID: "margherita", Quantity: 1}}},
			{RestaurantID: "biryani-kitchen", Items: []domain.Selection{{ItemID: "chicken", Quantity: 1}}},
		},
	}, nil)
	_ = json.Unmarshal(upd, &sessA)
	_, planBody := doJSON(t, clientA, "POST", srv.URL+"/api/sessions/"+sessA.ID+"/plans", map[string]int{"version": sessA.Version}, nil)
	_ = json.Unmarshal(planBody, &sessA)
	_, confBody := doJSON(t, clientA, "POST", srv.URL+"/api/sessions/"+sessA.ID+"/confirm", map[string]any{
		"planId": sessA.Plan.ID, "version": sessA.Version, "mode": "regular", "consent": true, "idempotencyKey": "secret-idem-key-123",
	}, nil)
	if bytes.Contains(confBody, []byte("secret-idem-key-123")) || bytes.Contains(confBody, []byte("confirmationKey")) {
		t.Fatalf("confirmation key leaked in API response: %s", confBody)
	}
}

func TestCSRFAndContentTypeEnforcement(t *testing.T) {
	srv, _, _ := newTestServer(t)
	client := &http.Client{}

	// Scheme mismatch / cross-origin Origin must fail.
	r1, _ := doJSON(t, client, "POST", srv.URL+"/api/sessions", nil, map[string]string{"Origin": "https://evil.example"})
	if r1.StatusCode != 403 {
		t.Fatalf("cross-origin Origin got %d, want 403", r1.StatusCode)
	}
	// Sec-Fetch-Site: cross-site must fail.
	r2, _ := doJSON(t, client, "POST", srv.URL+"/api/sessions", nil, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if r2.StatusCode != 403 {
		t.Fatalf("Sec-Fetch-Site cross-site got %d, want 403", r2.StatusCode)
	}
	// Non-JSON content-type must fail (415).
	req, _ := http.NewRequest("POST", srv.URL+"/api/sessions", strings.NewReader("plain=1"))
	req.Header.Set("Content-Type", "text/plain")
	r3, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != 415 {
		t.Fatalf("text/plain POST got %d, want 415", r3.StatusCode)
	}
}

func TestRateLimitingAndUnknownFields(t *testing.T) {
	srv, _, _ := newTestServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Unknown fields rejected without leaking struct field details.
	_, body := doJSON(t, client, "POST", srv.URL+"/api/sessions", nil, nil)
	var sess domain.Session
	_ = json.Unmarshal(body, &sess)
	r, errBody := doJSON(t, client, "POST", srv.URL+"/api/sessions/"+sess.ID+"/plans", map[string]any{"version": 1, "role": "admin"}, nil)
	if r.StatusCode != 400 {
		t.Fatalf("unknown field got %d, want 400", r.StatusCode)
	}
	if bytes.Contains(errBody, []byte("role")) {
		t.Fatalf("verbose decode error leaked field name: %s", errBody)
	}

	// Exceed session creation burst (10) -> expect 429 with Retry-After.
	got429 := false
	for i := 0; i < 15; i++ {
		res, _ := doJSON(t, client, "POST", srv.URL+"/api/sessions", nil, nil)
		if res.StatusCode == 429 {
			got429 = true
			if res.Header.Get("Retry-After") == "" {
				t.Fatal("429 missing Retry-After header")
			}
			break
		}
	}
	if !got429 {
		t.Fatal("expected 429 after exceeding session creation burst")
	}
}

func TestProxyAwareClientKeyAndSessionPruning(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://127.0.0.1:8080/", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("CF-Connecting-IP", "203.0.113.10")
	req.Header.Set("X-Forwarded-For", "198.51.100.20, 203.0.113.10")
	if got := clientKey(req, false); got != "127.0.0.1" {
		t.Fatalf("untrusted proxy used spoofed IP: %s", got)
	}
	if got := clientKey(req, true); got != "203.0.113.10" {
		t.Fatalf("trusted proxy expected CF-Connecting-IP, got %s", got)
	}

	_, db, _ := newTestServer(t)
	s1, err := db.Create(context.Background(), strings.Repeat("a", 32))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := db.PruneExpired(context.Background(), 0); err != nil || n != 0 {
		t.Fatalf("prune disabled got n=%d err=%v", n, err)
	}
	// Session just created should survive a 1-hour TTL prune.
	if n, err := db.PruneExpired(context.Background(), 1); err != nil || n != 0 {
		t.Fatalf("fresh session pruned: n=%d err=%v", n, err)
	}
	if _, err := db.Get(context.Background(), s1.ID, strings.Repeat("a", 32)); err != nil {
		t.Fatalf("fresh session missing: %v", err)
	}
	// Backdate via PruneExpired boundary: prove an expired session is actually deleted.
	time.Sleep(1100 * time.Millisecond)
	if n, err := db.PruneExpired(context.Background(), 1*time.Millisecond); err != nil || n != 1 {
		t.Fatalf("expired session not pruned: n=%d err=%v", n, err)
	}
	if err := db.ExistsForOwner(context.Background(), s1.ID, strings.Repeat("a", 32)); err != store.ErrNotFound {
		t.Fatalf("expected ErrNotFound after prune, got %v", err)
	}
}
