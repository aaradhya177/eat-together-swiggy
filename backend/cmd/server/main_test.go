package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPrivateDemo(t *testing.T) {
	handler := privateDemo(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), "test-password")
	for _, path := range []string{"/", "/api/restaurants", "/images/brand-mark.svg"} {
		for _, test := range []struct {
			user, password string
			status         int
		}{
			{"", "", http.StatusUnauthorized},
			{"eat-together", "wrong", http.StatusUnauthorized},
			{"other", "test-password", http.StatusUnauthorized},
			{"eat-together", "test-password", http.StatusNoContent},
		} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			if test.user != "" {
				request.SetBasicAuth(test.user, test.password)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Errorf("%s: got %d, want %d", path, response.Code, test.status)
			}
		}
	}
}
