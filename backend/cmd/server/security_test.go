package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	h := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), false, true)

	// Plain HTTP: security headers present, HSTS omitted.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil))
	for _, hdr := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Permissions-Policy", "Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy", "Content-Security-Policy", "X-Robots-Tag"} {
		if rec.Header().Get(hdr) == "" {
			t.Errorf("missing security header %s on HTTP response", hdr)
		}
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must not be emitted on plain HTTP local dev responses")
	}

	// HTTPS: HSTS must be emitted.
	recTLS := httptest.NewRecorder()
	h.ServeHTTP(recTLS, httptest.NewRequest(http.MethodGet, "https://staging.example/", nil))
	if recTLS.Header().Get("Strict-Transport-Security") == "" {
		t.Error("missing HSTS header on HTTPS response")
	}

	// Spoofed X-Forwarded-Proto must be ignored when trustProxy=false.
	recSpoof := httptest.NewRecorder()
	reqSpoof := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil)
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Header().Get("Strict-Transport-Security") != "" {
		t.Error("spoofed X-Forwarded-Proto enabled HSTS with trustProxy=false")
	}
}

func TestStaticHandlerDisablesDirectoryListingAndCachesAssets(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "assets"), 0700)
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("ok"), 0600)
	_ = os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0600)
	h := staticHandler(dir)

	recDir := httptest.NewRecorder()
	h.ServeHTTP(recDir, httptest.NewRequest(http.MethodGet, "/assets/", nil))
	if recDir.Code != http.StatusNotFound {
		t.Fatalf("directory listing /assets/ got %d, want 404", recDir.Code)
	}

	recAsset := httptest.NewRecorder()
	h.ServeHTTP(recAsset, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if recAsset.Code != http.StatusOK || recAsset.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("asset response unexpected: code=%d cc=%s", recAsset.Code, recAsset.Header().Get("Cache-Control"))
	}
}

func TestReviewLogoutClearsCookieAndRejectsCrossSite(t *testing.T) {
	const secret = "synthetic-staging-secret-123456"
	handler := privateDemo(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), secret)

	cross := httptest.NewRecorder()
	reqCross := httptest.NewRequest(http.MethodPost, "https://staging.example/review/logout", nil)
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	handler.ServeHTTP(cross, reqCross)
	if cross.Code != http.StatusForbidden {
		t.Fatalf("cross-site logout got %d, want 403", cross.Code)
	}

	originCross := httptest.NewRecorder()
	reqOrigin := httptest.NewRequest(http.MethodPost, "https://staging.example/review/logout", nil)
	reqOrigin.Header.Set("Origin", "https://evil.example")
	handler.ServeHTTP(originCross, reqOrigin)
	if originCross.Code != http.StatusForbidden {
		t.Fatalf("cross-origin logout got %d, want 403", originCross.Code)
	}

	okRec := httptest.NewRecorder()
	handler.ServeHTTP(okRec, httptest.NewRequest(http.MethodPost, "https://staging.example/review/logout", nil))
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("same-origin logout got %d, want 204", okRec.Code)
	}
	cookies := okRec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge != -1 {
		t.Fatalf("expected clearing cookie with MaxAge=-1, got %+v", cookies)
	}
}
