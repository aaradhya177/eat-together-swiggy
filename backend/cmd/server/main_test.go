package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPrivateDemo(t *testing.T) {
	const secret = "test-password"
	handler := privateDemo(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Write([]byte("checkout"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}), secret)
	link := "/review/" + reviewCredential(secret, "eat-together-review-link")
	request := httptest.NewRequest(http.MethodGet, "https://demo.example"+link, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Location") != "" || response.Body.String() != "checkout" {
		t.Fatalf("valid link should serve the checkout at the shareable URL, got %d", response.Code)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("expected a protected browser access cookie")
	}
	if response.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("review link must not leak through referrers")
	}
	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/review/wrong", nil))
	if invalid.Code != http.StatusNotFound || len(invalid.Result().Cookies()) != 0 {
		t.Fatal("invalid review link granted access")
	}
	for _, path := range []string{"/", "/api/restaurants", "/images/brand-mark.svg"} {
		authorizedStatus := http.StatusNoContent
		if path == "/" {
			authorizedStatus = http.StatusOK
		}
		for _, test := range []struct {
			cookie *http.Cookie
			status int
		}{
			{nil, http.StatusForbidden},
			{&http.Cookie{Name: reviewCookie, Value: "wrong"}, http.StatusForbidden},
			{&http.Cookie{Name: reviewCookie, Value: reviewCredential(secret, "eat-together-review-link")}, http.StatusForbidden},
			{cookies[0], authorizedStatus},
		} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			if test.cookie != nil {
				request.AddCookie(test.cookie)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Errorf("%s: got %d, want %d", path, response.Code, test.status)
			}
			if response.Header().Get("WWW-Authenticate") != "" {
				t.Error("unexpected browser sign-in prompt")
			}
		}
	}
}
